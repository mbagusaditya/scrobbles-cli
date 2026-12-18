package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const (
	// CurrentSchemaVersion is the latest forward-only schema version managed by this binary.
	CurrentSchemaVersion = 4

	// TargetPageSizeBytes tunes SQLite B-Tree page overhead for compact local storage.
	TargetPageSizeBytes = 8192

	remoteSchemaVersionKey = "user_version"
)

var (
	// ErrSchemaTooNew indicates the database schema version is newer than this binary supports.
	ErrSchemaTooNew = errors.New("database schema version is newer than supported by this CLI version")
)

type migration struct {
	version     int
	description string
	up          func(ctx context.Context, tx *sql.Tx) error
}

// migrations defines forward-only schema upgrades starting after baseline v2.
var migrations = []migration{
	{
		version:     3,
		description: "prune redundant indexes, add partial/composite indexes, add alias tables",
		up:          migrateV2ToV3,
	},
	{
		version:     4,
		description: "normalize scrobble_logs with NULL-when-identical raw_artist/raw_title and split partial unique indexes",
		up:          migrateV3ToV4,
	},
}

// CurrentVersion reads PRAGMA user_version from the database.
func CurrentVersion(ctx context.Context, sqlDB *sql.DB) (int, error) {
	var version int
	if err := sqlDB.QueryRowContext(ctx, `PRAGMA user_version;`).Scan(&version); err != nil {
		return 0, fmt.Errorf("read schema user_version: %w", err)
	}
	return version, nil
}

// Migrate brings the database schema forward to CurrentSchemaVersion.
// It handles three cases safely:
//   - Fresh empty database (user_version = 0, no core tables): creates full v4 schema directly.
//   - Legacy v2 database (user_version = 0, core tables exist): upgrades in-place v2 -> v3 -> v4.
//   - Versioned database (user_version >= 2): applies pending forward-only migrations.
func Migrate(ctx context.Context, sqlDB *sql.DB) error {
	if sqlDB == nil {
		return errors.New("database handle is nil")
	}

	version, err := CurrentVersion(ctx, sqlDB)
	if err != nil {
		return err
	}

	if version > CurrentSchemaVersion {
		return fmt.Errorf("%w: db=%d, supported=%d", ErrSchemaTooNew, version, CurrentSchemaVersion)
	}
	if version == CurrentSchemaVersion {
		return nil
	}

	if version == 0 {
		hasLegacy, err := tableExists(ctx, sqlDB, "artists")
		if err != nil {
			return fmt.Errorf("inspect existing schema: %w", err)
		}
		if !hasLegacy {
			return initializeLatestSchema(ctx, sqlDB)
		}
		// Legacy v2 database created before PRAGMA user_version adoption.
		version = 2
	}

	for _, m := range migrations {
		if m.version <= version {
			continue
		}
		if err := applyMigration(ctx, sqlDB, m); err != nil {
			return fmt.Errorf("apply schema migration v%d (%s): %w", m.version, m.description, err)
		}
		version = m.version
	}

	return nil
}

// OptimizeLocalStorage applies the target page size and compacts the SQLite file.
// Must NOT be called inside a transaction. Call only for local SQLite files, not remote Turso.
func OptimizeLocalStorage(ctx context.Context, sqlDB *sql.DB) error {
	if sqlDB == nil {
		return errors.New("database handle is nil")
	}

	stmt := fmt.Sprintf(`PRAGMA page_size = %d;`, TargetPageSizeBytes)
	if _, err := sqlDB.ExecContext(ctx, stmt); err != nil {
		return fmt.Errorf("set page_size to %d: %w", TargetPageSizeBytes, err)
	}
	if _, err := sqlDB.ExecContext(ctx, `VACUUM;`); err != nil {
		return fmt.Errorf("vacuum database: %w", err)
	}
	return nil
}

func tableExists(ctx context.Context, sqlDB *sql.DB, tableName string) (bool, error) {
	var name string
	err := sqlDB.QueryRowContext(
		ctx,
		`SELECT name FROM sqlite_master WHERE type = 'table' AND name = ? LIMIT 1;`,
		tableName,
	).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func initializeLatestSchema(ctx context.Context, sqlDB *sql.DB) error {
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin v%d initialization transaction: %w", CurrentSchemaVersion, err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	if err := execStatements(ctx, tx, schemaV4Statements); err != nil {
		return fmt.Errorf("initialize v%d schema: %w", CurrentSchemaVersion, err)
	}
	if err := setUserVersion(ctx, tx, CurrentSchemaVersion); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit v%d schema initialization: %w", CurrentSchemaVersion, err)
	}
	return nil
}

func applyMigration(ctx context.Context, sqlDB *sql.DB, m migration) error {
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	if err := m.up(ctx, tx); err != nil {
		return err
	}
	if err := setUserVersion(ctx, tx, m.version); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

func setUserVersion(ctx context.Context, tx *sql.Tx, version int) error {
	stmt := fmt.Sprintf(`PRAGMA user_version = %d;`, version)
	if _, err := tx.ExecContext(ctx, stmt); err != nil {
		return fmt.Errorf("set user_version to %d: %w", version, err)
	}
	return nil
}

func execStatements(ctx context.Context, tx *sql.Tx, stmts []string) error {
	for _, stmt := range stmts {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("exec %q: %w", stmt, err)
		}
	}
	return nil
}

func migrateV2ToV3Statements() []string {
	return []string{
		// 1. Add DB-backed canonical alias tables.
		createArtistAliasesTableSQL,
		createTrackAliasesTableSQL,

		// 2. Drop redundant or superseded v2 indexes.
		`DROP INDEX IF EXISTS artists_name_unique;`,
		`DROP INDEX IF EXISTS idx_tracks_artist_id;`,
		`DROP INDEX IF EXISTS idx_scrobble_logs_artist_title;`,
		`DROP INDEX IF EXISTS idx_scrobble_logs_raw_artist;`,
		`DROP INDEX IF EXISTS idx_scrobble_logs_artist_album;`,
		`DROP INDEX IF EXISTS idx_scrobble_logs_track_id;`,
		`DROP INDEX IF EXISTS idx_scrobble_logs_unresolved;`,
		`DROP INDEX IF EXISTS idx_scrobble_logs_valid_albums;`,

		// 3. Ensure core indexes match audited v3 definitions.
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_artists_name ON artists (name);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_tracks_artist_title_album ON tracks (artist_id, title, album_name);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_scrobble_logs_unique_event ON scrobble_logs (raw_artist, raw_title, played_at);`,
		`CREATE INDEX IF NOT EXISTS idx_scrobble_logs_played_at ON scrobble_logs (played_at);`,
		`CREATE INDEX IF NOT EXISTS idx_scrobble_logs_artist_played ON scrobble_logs (raw_artist, played_at);`,
		`CREATE INDEX IF NOT EXISTS idx_scrobble_logs_valid_albums ON scrobble_logs (raw_album COLLATE NOCASE);`,
		`CREATE INDEX IF NOT EXISTS idx_scrobble_logs_unresolved ON scrobble_logs (raw_artist, raw_title) WHERE track_id IS NULL;`,
		`CREATE INDEX IF NOT EXISTS idx_scrobble_logs_track_played ON scrobble_logs (track_id, played_at);`,

		// 4. Create alias indexes.
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_artist_aliases_alias_name ON artist_aliases (alias_name COLLATE NOCASE);`,
		`CREATE INDEX IF NOT EXISTS idx_artist_aliases_canonical_name ON artist_aliases (canonical_name COLLATE NOCASE);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_track_aliases_artist_alias ON track_aliases (artist_name COLLATE NOCASE, alias_title COLLATE NOCASE);`,
		`CREATE INDEX IF NOT EXISTS idx_track_aliases_artist_canonical ON track_aliases (artist_name COLLATE NOCASE, canonical_title COLLATE NOCASE);`,
	}
}

func migrateV3ToV4Statements() []string {
	return []string{
		// 1. Rebuild scrobble_logs with nullable raw_title and raw_artist.
		`DROP TABLE IF EXISTS scrobble_logs_new;`,
		`CREATE TABLE scrobble_logs_new (
			id text PRIMARY KEY NOT NULL,
			track_id text,
			raw_title text,
			raw_artist text,
			raw_album text,
			played_at integer NOT NULL,
			created_at integer NOT NULL,
			CONSTRAINT fk_scrobble_logs_track_id_tracks_id_fk FOREIGN KEY (track_id) REFERENCES tracks(id) ON DELETE SET NULL
		);`,

		// 2. Copy data while nulling out raw_title / raw_artist when identical to master tables.
		`INSERT INTO scrobble_logs_new (id, track_id, raw_title, raw_artist, raw_album, played_at, created_at)
		SELECT
			sl.id,
			sl.track_id,
			CASE
				WHEN sl.track_id IS NOT NULL AND t.id IS NOT NULL AND sl.raw_title = t.title THEN NULL
				ELSE sl.raw_title
			END,
			CASE
				WHEN sl.track_id IS NOT NULL AND a.id IS NOT NULL AND sl.raw_artist = a.name THEN NULL
				ELSE sl.raw_artist
			END,
			sl.raw_album,
			sl.played_at,
			sl.created_at
		FROM scrobble_logs sl
		LEFT JOIN tracks t ON t.id = sl.track_id
		LEFT JOIN artists a ON a.id = t.artist_id;`,

		// 3. Swap table.
		`DROP TABLE scrobble_logs;`,
		`ALTER TABLE scrobble_logs_new RENAME TO scrobble_logs;`,

		// 4. Recreate v4 indexes (split unique index + partial artist_played index).
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_scrobble_logs_unique_linked ON scrobble_logs (track_id, played_at) WHERE track_id IS NOT NULL;`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_scrobble_logs_unique_unlinked ON scrobble_logs (raw_artist, raw_title, played_at) WHERE track_id IS NULL;`,
		`CREATE INDEX IF NOT EXISTS idx_scrobble_logs_played_at ON scrobble_logs (played_at);`,
		`CREATE INDEX IF NOT EXISTS idx_scrobble_logs_artist_played ON scrobble_logs (raw_artist, played_at) WHERE raw_artist IS NOT NULL;`,
		`CREATE INDEX IF NOT EXISTS idx_scrobble_logs_valid_albums ON scrobble_logs (raw_album COLLATE NOCASE);`,
		`CREATE INDEX IF NOT EXISTS idx_scrobble_logs_unresolved ON scrobble_logs (raw_artist, raw_title) WHERE track_id IS NULL;`,
		`CREATE INDEX IF NOT EXISTS idx_scrobble_logs_track_played ON scrobble_logs (track_id, played_at);`,
	}
}

func migrateV2ToV3(ctx context.Context, tx *sql.Tx) error {
	return execStatements(ctx, tx, migrateV2ToV3Statements())
}

func migrateV3ToV4(ctx context.Context, tx *sql.Tx) error {
	return execStatements(ctx, tx, migrateV3ToV4Statements())
}

const createSchemaMetaTableSQL = `
CREATE TABLE IF NOT EXISTS _schema_meta (
	key   text PRIMARY KEY NOT NULL,
	value text NOT NULL
);`

const createArtistAliasesTableSQL = `
CREATE TABLE IF NOT EXISTS artist_aliases (
	id text PRIMARY KEY NOT NULL,
	alias_name text NOT NULL COLLATE NOCASE,
	canonical_name text NOT NULL,
	source text NOT NULL DEFAULT 'manual',
	created_at integer NOT NULL,
	updated_at integer NOT NULL,
	CONSTRAINT chk_artist_aliases_not_self CHECK (LOWER(TRIM(alias_name)) != LOWER(TRIM(canonical_name)))
);`

const createTrackAliasesTableSQL = `
CREATE TABLE IF NOT EXISTS track_aliases (
	id text PRIMARY KEY NOT NULL,
	artist_name text NOT NULL COLLATE NOCASE,
	alias_title text NOT NULL COLLATE NOCASE,
	canonical_title text NOT NULL,
	source text NOT NULL DEFAULT 'manual',
	created_at integer NOT NULL,
	updated_at integer NOT NULL,
	CONSTRAINT chk_track_aliases_not_self CHECK (LOWER(TRIM(alias_title)) != LOWER(TRIM(canonical_title)))
);`

var schemaV4Statements = []string{
	`CREATE TABLE IF NOT EXISTS artists (
		id text PRIMARY KEY NOT NULL,
		name text NOT NULL,
		mbid text,
		image_url text,
		created_at integer NOT NULL
	);`,
	`CREATE TABLE IF NOT EXISTS tracks (
		id text PRIMARY KEY NOT NULL,
		artist_id text NOT NULL,
		title text NOT NULL,
		album_name text,
		duration_ms integer,
		created_at integer NOT NULL,
		cover_url text,
		CONSTRAINT fk_tracks_artist_id_artists_id_fk FOREIGN KEY (artist_id) REFERENCES artists(id) ON DELETE CASCADE
	);`,
	`CREATE TABLE IF NOT EXISTS scrobble_logs (
		id text PRIMARY KEY NOT NULL,
		track_id text,
		raw_title text,
		raw_artist text,
		raw_album text,
		played_at integer NOT NULL,
		created_at integer NOT NULL,
		CONSTRAINT fk_scrobble_logs_track_id_tracks_id_fk FOREIGN KEY (track_id) REFERENCES tracks(id) ON DELETE SET NULL
	);`,
	createArtistAliasesTableSQL,
	createTrackAliasesTableSQL,
	`CREATE UNIQUE INDEX IF NOT EXISTS idx_artists_name ON artists (name);`,
	`CREATE UNIQUE INDEX IF NOT EXISTS idx_tracks_artist_title_album ON tracks (artist_id, title, album_name);`,
	`CREATE UNIQUE INDEX IF NOT EXISTS idx_scrobble_logs_unique_linked ON scrobble_logs (track_id, played_at) WHERE track_id IS NOT NULL;`,
	`CREATE UNIQUE INDEX IF NOT EXISTS idx_scrobble_logs_unique_unlinked ON scrobble_logs (raw_artist, raw_title, played_at) WHERE track_id IS NULL;`,
	`CREATE INDEX IF NOT EXISTS idx_scrobble_logs_played_at ON scrobble_logs (played_at);`,
	`CREATE INDEX IF NOT EXISTS idx_scrobble_logs_artist_played ON scrobble_logs (raw_artist, played_at) WHERE raw_artist IS NOT NULL;`,
	`CREATE INDEX IF NOT EXISTS idx_scrobble_logs_valid_albums ON scrobble_logs (raw_album COLLATE NOCASE);`,
	`CREATE INDEX IF NOT EXISTS idx_scrobble_logs_unresolved ON scrobble_logs (raw_artist, raw_title) WHERE track_id IS NULL;`,
	`CREATE INDEX IF NOT EXISTS idx_scrobble_logs_track_played ON scrobble_logs (track_id, played_at);`,
	`CREATE UNIQUE INDEX IF NOT EXISTS idx_artist_aliases_alias_name ON artist_aliases (alias_name COLLATE NOCASE);`,
	`CREATE INDEX IF NOT EXISTS idx_artist_aliases_canonical_name ON artist_aliases (canonical_name COLLATE NOCASE);`,
	`CREATE UNIQUE INDEX IF NOT EXISTS idx_track_aliases_artist_alias ON track_aliases (artist_name COLLATE NOCASE, alias_title COLLATE NOCASE);`,
	`CREATE INDEX IF NOT EXISTS idx_track_aliases_artist_canonical ON track_aliases (artist_name COLLATE NOCASE, canonical_title COLLATE NOCASE);`,
}

// EnsureRemoteSchema verifies the remote Turso (libSQL) schema version with a single
// fast SELECT against _schema_meta. It only executes idempotent DDL/DML statements when
// the metadata table is missing or behind CurrentSchemaVersion, avoiding PRAGMA user_version
// and interactive transactions (which can trigger HTTP /v2/pipeline EOF drops).
func EnsureRemoteSchema(ctx context.Context, sqlDB *sql.DB) error {
	if sqlDB == nil {
		return errors.New("database handle is nil")
	}

	// Fast path: 1 round-trip to Turso when already at CurrentSchemaVersion.
	remoteVersion, ok, err := readRemoteSchemaVersion(ctx, sqlDB)
	if err == nil && ok {
		if remoteVersion > CurrentSchemaVersion {
			return fmt.Errorf("%w: remote=%d, supported=%d", ErrSchemaTooNew, remoteVersion, CurrentSchemaVersion)
		}
		if remoteVersion == CurrentSchemaVersion {
			return nil
		}
	}

	hasCore, err := tableExists(ctx, sqlDB, "artists")
	if err != nil {
		return fmt.Errorf("inspect remote schema: %w", err)
	}

	var stmts []string
	if !hasCore {
		stmts = schemaV4Statements
	} else {
		if !ok || remoteVersion < 3 {
			stmts = append(stmts, migrateV2ToV3Statements()...)
		}
		if !ok || remoteVersion < 4 {
			stmts = append(stmts, migrateV3ToV4Statements()...)
		}
	}

	for _, stmt := range stmts {
		if _, err := sqlDB.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("exec %q: %w", stmt, err)
		}
	}

	if err := writeRemoteSchemaVersion(ctx, sqlDB, CurrentSchemaVersion); err != nil {
		return err
	}

	return nil
}

func readRemoteSchemaVersion(ctx context.Context, sqlDB *sql.DB) (int, bool, error) {
	var raw string
	err := sqlDB.QueryRowContext(
		ctx,
		`SELECT value FROM _schema_meta WHERE key = ? LIMIT 1;`,
		remoteSchemaVersionKey,
	).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}

	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return 0, false, err
	}
	return v, true, nil
}

func writeRemoteSchemaVersion(ctx context.Context, sqlDB *sql.DB, version int) error {
	if _, err := sqlDB.ExecContext(ctx, createSchemaMetaTableSQL); err != nil {
		return fmt.Errorf("ensure remote _schema_meta table: %w", err)
	}
	if _, err := sqlDB.ExecContext(
		ctx,
		`INSERT INTO _schema_meta (key, value) VALUES (?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value;`,
		remoteSchemaVersionKey,
		strconv.Itoa(version),
	); err != nil {
		return fmt.Errorf("update remote schema version to %d: %w", version, err)
	}
	return nil
}

func tableExistsTx(ctx context.Context, tx *sql.Tx, tableName string) (bool, error) {
	var name string
	err := tx.QueryRowContext(
		ctx,
		`SELECT name FROM sqlite_master WHERE type = 'table' AND name = ? LIMIT 1;`,
		tableName,
	).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}
