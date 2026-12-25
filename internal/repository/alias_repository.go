package repository

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mbagusaditya/scrobbles-cli/internal/config"
	"github.com/mbagusaditya/scrobbles-cli/internal/model"
)

// AliasRepository defines SQLite persistence for canonical artist and track alias rules.
type AliasRepository interface {
	Load(ctx context.Context) (*model.AliasConfig, error)
	ListArtistAliases(ctx context.Context) ([]model.ArtistAlias, error)
	ListTrackAliases(ctx context.Context) ([]model.TrackAlias, error)
	UpsertArtistAlias(ctx context.Context, alias model.ArtistAlias) error
	DeleteArtistAlias(ctx context.Context, from string) (bool, error)
	UpsertTrackAlias(ctx context.Context, alias model.TrackAlias) error
	DeleteTrackAlias(ctx context.Context, artist, from string) (bool, error)
	ImportBatch(ctx context.Context, cfg *model.AliasConfig, source model.AliasSource) (model.AliasImportResult, error)
	ListAuditLinkedRows(ctx context.Context, artistFilter string) ([]model.AliasAuditLinkedRow, error)
	ListAuditArtists(ctx context.Context) ([]model.AliasAuditMasterArtist, error)
	ListAuditTracks(ctx context.Context) ([]model.AliasAuditMasterTrack, error)
}

// JSONAliasRepository defines file-based persistence for aliases.json import/export.
type JSONAliasRepository interface {
	Location() string
	Load() (*model.AliasConfig, error)
	Save(cfg *model.AliasConfig) error
}

var (
	_ AliasRepository     = (*sqliteAliasRepository)(nil)
	_ JSONAliasRepository = (*jsonAliasRepository)(nil)
)

type sqliteAliasRepository struct {
	db *sql.DB
}

// NewAliasRepository creates a SQLite/Turso-backed AliasRepository.
func NewAliasRepository(db *sql.DB) AliasRepository {
	return &sqliteAliasRepository{db: db}
}

func (r *sqliteAliasRepository) Load(ctx context.Context) (*model.AliasConfig, error) {
	artists, err := r.ListArtistAliases(ctx)
	if err != nil {
		return nil, err
	}

	tracks, err := r.ListTrackAliases(ctx)
	if err != nil {
		return nil, err
	}

	return &model.AliasConfig{
		Artists: artists,
		Tracks:  tracks,
	}, nil
}

func (r *sqliteAliasRepository) ListArtistAliases(ctx context.Context) ([]model.ArtistAlias, error) {
	const query = `
		SELECT id, alias_name, canonical_name, source, created_at, updated_at
		FROM artist_aliases
		ORDER BY alias_name COLLATE NOCASE ASC;
	`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list artist aliases: %w", err)
	}
	defer rows.Close()

	var result []model.ArtistAlias
	for rows.Next() {
		var item model.ArtistAlias
		var source string
		if err := rows.Scan(
			&item.ID,
			&item.From,
			&item.To,
			&source,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan artist alias: %w", err)
		}
		item.Source = model.AliasSource(source)
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate artist aliases: %w", err)
	}

	return result, nil
}

func (r *sqliteAliasRepository) ListTrackAliases(ctx context.Context) ([]model.TrackAlias, error) {
	const query = `
		SELECT id, artist_name, alias_title, canonical_title, source, created_at, updated_at
		FROM track_aliases
		ORDER BY artist_name COLLATE NOCASE ASC, alias_title COLLATE NOCASE ASC;
	`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list track aliases: %w", err)
	}
	defer rows.Close()

	var result []model.TrackAlias
	for rows.Next() {
		var item model.TrackAlias
		var source string
		if err := rows.Scan(
			&item.ID,
			&item.Artist,
			&item.From,
			&item.To,
			&source,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan track alias: %w", err)
		}
		item.Source = model.AliasSource(source)
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate track aliases: %w", err)
	}

	return result, nil
}

func (r *sqliteAliasRepository) UpsertArtistAlias(ctx context.Context, alias model.ArtistAlias) error {
	from := strings.TrimSpace(alias.From)
	to := strings.TrimSpace(alias.To)
	if from == "" || to == "" {
		return errors.New("artist alias 'from' and 'to' values are required")
	}

	id := alias.ID
	if id == "" {
		var err error
		id, err = generateAliasID()
		if err != nil {
			return fmt.Errorf("generate artist alias id: %w", err)
		}
	}

	source := normalizeAliasSource(alias.Source)
	now := time.Now().Unix()
	createdAt := alias.CreatedAt
	if createdAt == 0 {
		createdAt = now
	}
	updatedAt := alias.UpdatedAt
	if updatedAt == 0 {
		updatedAt = now
	}

	const query = `
		INSERT INTO artist_aliases (id, alias_name, canonical_name, source, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(alias_name) DO UPDATE SET
			canonical_name = excluded.canonical_name,
			source = excluded.source,
			updated_at = excluded.updated_at;
	`

	if _, err := r.db.ExecContext(ctx, query, id, from, to, string(source), createdAt, updatedAt); err != nil {
		return fmt.Errorf("upsert artist alias %q -> %q: %w", from, to, err)
	}
	return nil
}

func (r *sqliteAliasRepository) DeleteArtistAlias(ctx context.Context, from string) (bool, error) {
	trimmed := strings.TrimSpace(from)
	if trimmed == "" {
		return false, errors.New("artist alias 'from' value is required")
	}

	const query = `DELETE FROM artist_aliases WHERE alias_name = ? COLLATE NOCASE;`
	res, err := r.db.ExecContext(ctx, query, trimmed)
	if err != nil {
		return false, fmt.Errorf("delete artist alias %q: %w", trimmed, err)
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("check deleted artist alias rows: %w", err)
	}
	return affected > 0, nil
}

func (r *sqliteAliasRepository) UpsertTrackAlias(ctx context.Context, alias model.TrackAlias) error {
	artist := strings.TrimSpace(alias.Artist)
	from := strings.TrimSpace(alias.From)
	to := strings.TrimSpace(alias.To)
	if artist == "" || from == "" || to == "" {
		return errors.New("track alias 'artist', 'from', and 'to' values are required")
	}

	id := alias.ID
	if id == "" {
		var err error
		id, err = generateAliasID()
		if err != nil {
			return fmt.Errorf("generate track alias id: %w", err)
		}
	}

	source := normalizeAliasSource(alias.Source)
	now := time.Now().Unix()
	createdAt := alias.CreatedAt
	if createdAt == 0 {
		createdAt = now
	}
	updatedAt := alias.UpdatedAt
	if updatedAt == 0 {
		updatedAt = now
	}

	const query = `
		INSERT INTO track_aliases (id, artist_name, alias_title, canonical_title, source, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(artist_name, alias_title) DO UPDATE SET
			canonical_title = excluded.canonical_title,
			source = excluded.source,
			updated_at = excluded.updated_at;
	`

	if _, err := r.db.ExecContext(ctx, query, id, artist, from, to, string(source), createdAt, updatedAt); err != nil {
		return fmt.Errorf("upsert track alias %q (%q -> %q): %w", artist, from, to, err)
	}
	return nil
}

func (r *sqliteAliasRepository) DeleteTrackAlias(ctx context.Context, artist, from string) (bool, error) {
	trimmedArtist := strings.TrimSpace(artist)
	trimmedFrom := strings.TrimSpace(from)
	if trimmedArtist == "" || trimmedFrom == "" {
		return false, errors.New("track alias 'artist' and 'from' values are required")
	}

	const query = `
		DELETE FROM track_aliases
		WHERE artist_name = ? COLLATE NOCASE AND alias_title = ? COLLATE NOCASE;
	`
	res, err := r.db.ExecContext(ctx, query, trimmedArtist, trimmedFrom)
	if err != nil {
		return false, fmt.Errorf("delete track alias %q (%q): %w", trimmedArtist, trimmedFrom, err)
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("check deleted track alias rows: %w", err)
	}
	return affected > 0, nil
}

func (r *sqliteAliasRepository) ImportBatch(
	ctx context.Context,
	cfg *model.AliasConfig,
	source model.AliasSource,
) (model.AliasImportResult, error) {
	var stats model.AliasImportResult
	if cfg == nil {
		return stats, nil
	}

	normSource := normalizeAliasSource(source)
	now := time.Now().Unix()

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return stats, fmt.Errorf("begin alias import transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	const artistQuery = `
		INSERT INTO artist_aliases (id, alias_name, canonical_name, source, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(alias_name) DO NOTHING;
	`
	artistStmt, err := tx.PrepareContext(ctx, artistQuery)
	if err != nil {
		return stats, fmt.Errorf("prepare artist alias import statement: %w", err)
	}
	defer artistStmt.Close()

	for _, item := range cfg.Artists {
		from := strings.TrimSpace(item.From)
		to := strings.TrimSpace(item.To)
		if from == "" || to == "" {
			stats.ArtistsSkipped++
			continue
		}

		id := item.ID
		if id == "" {
			id, err = generateAliasID()
			if err != nil {
				return stats, fmt.Errorf("generate artist alias id: %w", err)
			}
		}

		res, err := artistStmt.ExecContext(ctx, id, from, to, string(normSource), now, now)
		if err != nil {
			return stats, fmt.Errorf("import artist alias %q -> %q: %w", from, to, err)
		}

		affected, err := res.RowsAffected()
		if err != nil {
			return stats, fmt.Errorf("check imported artist alias rows: %w", err)
		}
		if affected > 0 {
			stats.ArtistsInserted++
		} else {
			stats.ArtistsSkipped++
		}
	}

	const trackQuery = `
		INSERT INTO track_aliases (id, artist_name, alias_title, canonical_title, source, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(artist_name, alias_title) DO NOTHING;
	`
	trackStmt, err := tx.PrepareContext(ctx, trackQuery)
	if err != nil {
		return stats, fmt.Errorf("prepare track alias import statement: %w", err)
	}
	defer trackStmt.Close()

	for _, item := range cfg.Tracks {
		artist := strings.TrimSpace(item.Artist)
		from := strings.TrimSpace(item.From)
		to := strings.TrimSpace(item.To)
		if artist == "" || from == "" || to == "" {
			stats.TracksSkipped++
			continue
		}

		id := item.ID
		if id == "" {
			id, err = generateAliasID()
			if err != nil {
				return stats, fmt.Errorf("generate track alias id: %w", err)
			}
		}

		res, err := trackStmt.ExecContext(ctx, id, artist, from, to, string(normSource), now, now)
		if err != nil {
			return stats, fmt.Errorf("import track alias %q (%q -> %q): %w", artist, from, to, err)
		}

		affected, err := res.RowsAffected()
		if err != nil {
			return stats, fmt.Errorf("check imported track alias rows: %w", err)
		}
		if affected > 0 {
			stats.TracksInserted++
		} else {
			stats.TracksSkipped++
		}
	}

	if err := tx.Commit(); err != nil {
		return stats, fmt.Errorf("commit alias import transaction: %w", err)
	}

	return stats, nil
}

// ListAuditLinkedRows retrieves only linked scrobble_logs rows where raw_artist or raw_title
// is non-NULL (leveraging v4 NULL-when-identical storage to skip already-exact rows).
func (r *sqliteAliasRepository) ListAuditLinkedRows(ctx context.Context, artistFilter string) ([]model.AliasAuditLinkedRow, error) {
	query := `
		SELECT
			sl.id,
			sl.track_id,
			sl.raw_artist,
			sl.raw_title,
			a.name,
			t.title,
			sl.played_at
		FROM scrobble_logs sl
		JOIN tracks t ON t.id = sl.track_id
		JOIN artists a ON a.id = t.artist_id
		WHERE sl.track_id IS NOT NULL
		  AND (sl.raw_artist IS NOT NULL OR sl.raw_title IS NOT NULL)
	`
	var args []any
	if trimmed := strings.TrimSpace(artistFilter); trimmed != "" {
		query += ` AND (a.name = ? COLLATE NOCASE OR sl.raw_artist = ? COLLATE NOCASE)`
		args = append(args, trimmed, trimmed)
	}
	query += ` ORDER BY sl.played_at DESC`

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list audit linked rows: %w", err)
	}
	defer rows.Close()

	var result []model.AliasAuditLinkedRow
	for rows.Next() {
		var item model.AliasAuditLinkedRow
		var rawArtist, rawTitle sql.NullString
		if err := rows.Scan(
			&item.ID,
			&item.TrackID,
			&rawArtist,
			&rawTitle,
			&item.CanonicalArtist,
			&item.CanonicalTitle,
			&item.PlayedAt,
		); err != nil {
			return nil, fmt.Errorf("scan audit linked row: %w", err)
		}
		item.HasRawArtist = rawArtist.Valid
		item.RawArtist = rawArtist.String
		item.HasRawTitle = rawTitle.Valid
		item.RawTitle = rawTitle.String
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate audit linked rows: %w", err)
	}
	return result, nil
}

func (r *sqliteAliasRepository) ListAuditArtists(ctx context.Context) ([]model.AliasAuditMasterArtist, error) {
	const query = `SELECT id, name FROM artists ORDER BY name COLLATE NOCASE ASC;`
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list audit artists: %w", err)
	}
	defer rows.Close()

	var result []model.AliasAuditMasterArtist
	for rows.Next() {
		var item model.AliasAuditMasterArtist
		if err := rows.Scan(&item.ID, &item.Name); err != nil {
			return nil, fmt.Errorf("scan audit artist: %w", err)
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (r *sqliteAliasRepository) ListAuditTracks(ctx context.Context) ([]model.AliasAuditMasterTrack, error) {
	const query = `
		SELECT t.id, a.name, t.title
		FROM tracks t
		JOIN artists a ON a.id = t.artist_id
		ORDER BY a.name COLLATE NOCASE ASC, t.title COLLATE NOCASE ASC;
	`
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list audit tracks: %w", err)
	}
	defer rows.Close()

	var result []model.AliasAuditMasterTrack
	for rows.Next() {
		var item model.AliasAuditMasterTrack
		if err := rows.Scan(&item.ID, &item.ArtistName, &item.Title); err != nil {
			return nil, fmt.Errorf("scan audit track: %w", err)
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

type jsonAliasRepository struct {
	path string
}

// NewJSONAliasRepository creates a JSON file-backed repository for aliases.json import/export.
// If path is empty, the location is resolved via config.ResolveAliasPath().
func NewJSONAliasRepository(path string) (JSONAliasRepository, error) {
	if path == "" {
		var err error
		path, err = config.ResolveAliasPath()
		if err != nil {
			return nil, err
		}
	}

	return &jsonAliasRepository{path: path}, nil
}

func (r *jsonAliasRepository) Location() string {
	return r.path
}

func (r *jsonAliasRepository) Load() (*model.AliasConfig, error) {
	return config.LoadAliasConfig(r.path)
}

func (r *jsonAliasRepository) Save(cfg *model.AliasConfig) error {
	return config.SaveAliasConfig(r.path, cfg)
}

func normalizeAliasSource(source model.AliasSource) model.AliasSource {
	switch source {
	case model.AliasSourceImport, model.AliasSourceSuggest, model.AliasSourceManual:
		return source
	default:
		return model.AliasSourceManual
	}
}

func generateAliasID() (string, error) {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf[:]), nil
}
