package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
)

// ScrobbleRepository menangani persistensi dan pembacaan log riwayat scrobble.
type ScrobbleRepository interface {
	GetLastPlayedAt(ctx context.Context) (time.Time, error)
	InsertBatch(ctx context.Context, scrobbles []*model.Scrobble) (inserted int, skipped int, err error)
	List(ctx context.Context, filter model.ScrobbleListFilter) ([]*model.Scrobble, error)
}

var _ ScrobbleRepository = (*sqlScrobbleRepository)(nil)

type sqlScrobbleRepository struct {
	db *sql.DB
}

func NewScrobbleRepository(db *sql.DB) ScrobbleRepository {
	return &sqlScrobbleRepository{db: db}
}

func (r *sqlScrobbleRepository) GetLastPlayedAt(ctx context.Context) (time.Time, error) {
	const query = `SELECT MAX(played_at) FROM scrobble_logs`

	var maxPlayedAt sql.NullInt64
	if err := r.db.QueryRowContext(ctx, query).Scan(&maxPlayedAt); err != nil {
		return time.Time{}, fmt.Errorf("gagal query last played_at: %w", err)
	}

	if !maxPlayedAt.Valid {
		return time.Time{}, nil
	}
	return time.Unix(maxPlayedAt.Int64, 0).UTC(), nil
}

func (r *sqlScrobbleRepository) InsertBatch(ctx context.Context, scrobbles []*model.Scrobble) (inserted int, skipped int, err error) {
	if len(scrobbles) == 0 {
		return 0, 0, nil
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, fmt.Errorf("gagal memulai transaction: %w", err)
	}
	defer tx.Rollback()

	const query = `
		INSERT OR IGNORE INTO scrobble_logs
			(id, track_id, raw_title, raw_artist, raw_album, played_at, created_at)
		WITH incoming AS (
			SELECT
				COALESCE(
					(SELECT aa_in.canonical_name
					 FROM artist_aliases aa_in
					 WHERE aa_in.alias_name = TRIM(?) COLLATE NOCASE
					 LIMIT 1),
					TRIM(?)
				) AS canon_artist,
				TRIM(?) AS raw_title
		),
		incoming_resolved AS (
			SELECT
				i.canon_artist,
				COALESCE(
					(SELECT ta_in.canonical_title
					 FROM track_aliases ta_in
					 WHERE ta_in.artist_name = i.canon_artist COLLATE NOCASE
					   AND ta_in.alias_title = i.raw_title COLLATE NOCASE
					 LIMIT 1),
					i.raw_title
				) AS canon_title
			FROM incoming i
		)
		SELECT ?, ?, ?, ?, ?, ?, ?
		FROM incoming_resolved ir
		WHERE NOT EXISTS (
			SELECT 1
			FROM scrobble_logs sl
			LEFT JOIN tracks t ON t.id = sl.track_id
			LEFT JOIN artists a ON a.id = t.artist_id
			LEFT JOIN artist_aliases aa_db
				   ON aa_db.alias_name = TRIM(COALESCE(sl.raw_artist, a.name, '')) COLLATE NOCASE
			LEFT JOIN track_aliases ta_db
				   ON ta_db.artist_name = TRIM(COALESCE(aa_db.canonical_name, sl.raw_artist, a.name, '')) COLLATE NOCASE
				  AND ta_db.alias_title = TRIM(COALESCE(sl.raw_title, t.title, '')) COLLATE NOCASE
			WHERE sl.played_at = ?
			  AND LOWER(TRIM(COALESCE(aa_db.canonical_name, sl.raw_artist, a.name, ''))) = LOWER(ir.canon_artist)
			  AND LOWER(TRIM(COALESCE(ta_db.canonical_title, sl.raw_title, t.title, ''))) = LOWER(ir.canon_title)
		)
	`
	stmt, err := tx.PrepareContext(ctx, query)
	if err != nil {
		return 0, 0, fmt.Errorf("gagal menyiapkan statement insert scrobble: %w", err)
	}
	defer stmt.Close()

	for _, sc := range scrobbles {
		playedUnix := sc.PlayedAt.Unix()
		res, execErr := stmt.ExecContext(ctx,
			sc.RawArtist,
			sc.RawArtist,
			sc.RawTitle,
			sc.ID,
			sc.TrackID,
			sc.RawTitle,
			sc.RawArtist,
			sc.RawAlbum,
			playedUnix,
			sc.CreatedAt.Unix(),
			playedUnix,
		)
		if execErr != nil {
			return 0, 0, fmt.Errorf("gagal insert scrobble %q by %q: %w", sc.RawTitle, sc.RawArtist, execErr)
		}

		affected, affErr := res.RowsAffected()
		if affErr != nil {
			return 0, 0, fmt.Errorf("gagal membaca rows affected: %w", affErr)
		}
		if affected > 0 {
			inserted++
		} else {
			skipped++
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, 0, fmt.Errorf("gagal commit transaction: %w", err)
	}
	return inserted, skipped, nil
}

func (r *sqlScrobbleRepository) List(ctx context.Context, filter model.ScrobbleListFilter) ([]*model.Scrobble, error) {
	var conds []string
	var args []any

	if filter.Artist != "" {
		conds = append(conds, "COALESCE(sl.raw_artist, a.name) = ? COLLATE NOCASE")
		args = append(args, filter.Artist)
	}
	if filter.Album != "" {
		conds = append(conds, "sl.raw_album = ? COLLATE NOCASE")
		args = append(args, filter.Album)
	}
	if !filter.From.IsZero() {
		conds = append(conds, "sl.played_at >= ?")
		args = append(args, filter.From.Unix())
	}
	if !filter.To.IsZero() {
		conds = append(conds, "sl.played_at <= ?")
		args = append(args, filter.To.Unix())
	}

	whereClause := ""
	if len(conds) > 0 {
		whereClause = "WHERE " + strings.Join(conds, " AND ")
	}

	orderClause := "ORDER BY sl.played_at DESC, sl.id DESC"
	if filter.Reverse {
		orderClause = "ORDER BY sl.played_at ASC, sl.id ASC"
	}

	query := fmt.Sprintf(`
		SELECT
			sl.id,
			sl.track_id,
			COALESCE(sl.raw_title, t.title, '') AS raw_title,
			COALESCE(sl.raw_artist, a.name, '') AS raw_artist,
			sl.raw_album,
			sl.played_at,
			sl.created_at
		FROM scrobble_logs sl
		LEFT JOIN tracks t ON t.id = sl.track_id
		LEFT JOIN artists a ON a.id = t.artist_id
		%s
		%s
		LIMIT ? OFFSET ?
	`, whereClause, orderClause)

	args = append(args, filter.Limit, filter.Offset)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("gagal query list scrobbles: %w", err)
	}
	defer rows.Close()

	var results []*model.Scrobble
	for rows.Next() {
		var sc model.Scrobble
		var playedUnix, createdUnix int64

		if err := rows.Scan(
			&sc.ID,
			&sc.TrackID,
			&sc.RawTitle,
			&sc.RawArtist,
			&sc.RawAlbum,
			&playedUnix,
			&createdUnix,
		); err != nil {
			return nil, fmt.Errorf("gagal scan scrobble: %w", err)
		}

		sc.PlayedAt = time.Unix(playedUnix, 0).Local()
		sc.CreatedAt = time.Unix(createdUnix, 0).Local()
		results = append(results, &sc)
	}

	return results, rows.Err()
}
