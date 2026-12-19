package repository

import (
	"context"
	"database/sql"
	"fmt"
)

// ErasScrobbleRow is a lightweight projection for chronological era segmentation.
type ErasScrobbleRow struct {
	RawArtist string
	RawTitle  string
	PlayedAt  int64
}

// ErasRepository streams scrobble history for era analysis.
type ErasRepository interface {
	StreamAllScrobbles(ctx context.Context, fn func(row ErasScrobbleRow) error) error
}

var _ ErasRepository = (*sqlErasRepository)(nil)

type sqlErasRepository struct {
	db *sql.DB
}

func NewErasRepository(db *sql.DB) ErasRepository {
	return &sqlErasRepository{db: db}
}

func (r *sqlErasRepository) StreamAllScrobbles(ctx context.Context, fn func(row ErasScrobbleRow) error) error {
	const query = `
		SELECT
			COALESCE(sl.raw_artist, a.name, ''),
			COALESCE(sl.raw_title, t.title, ''),
			sl.played_at
		FROM scrobble_logs sl
		LEFT JOIN tracks t ON t.id = sl.track_id
		LEFT JOIN artists a ON a.id = t.artist_id
		ORDER BY sl.played_at ASC
	`
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return fmt.Errorf("failed to query scrobble logs for eras: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var row ErasScrobbleRow
		if err := rows.Scan(&row.RawArtist, &row.RawTitle, &row.PlayedAt); err != nil {
			return fmt.Errorf("failed to scan eras scrobble row: %w", err)
		}
		if err := fn(row); err != nil {
			return err
		}
	}
	return rows.Err()
}
