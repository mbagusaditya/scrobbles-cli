package repository

import (
	"context"
	"database/sql"
	"fmt"
)

// DailyScrobbleRow is a lightweight projection for computing MM-DD discoveries and snapshots.
type DailyScrobbleRow struct {
	RawArtist string
	RawTitle  string
	PlayedAt  int64
}

// DailyRepository streams scrobble history for On This Day and Discovery Birthday calculations.
type DailyRepository interface {
	StreamAllScrobbles(ctx context.Context, fn func(row DailyScrobbleRow) error) error
}

var _ DailyRepository = (*sqlDailyRepository)(nil)

type sqlDailyRepository struct {
	db *sql.DB
}

func NewDailyRepository(db *sql.DB) DailyRepository {
	return &sqlDailyRepository{db: db}
}

func (r *sqlDailyRepository) StreamAllScrobbles(ctx context.Context, fn func(row DailyScrobbleRow) error) error {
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
		return fmt.Errorf("failed to query scrobble logs for daily view: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var row DailyScrobbleRow
		if err := rows.Scan(&row.RawArtist, &row.RawTitle, &row.PlayedAt); err != nil {
			return fmt.Errorf("failed to scan daily scrobble row: %w", err)
		}
		if err := fn(row); err != nil {
			return err
		}
	}
	return rows.Err()
}
