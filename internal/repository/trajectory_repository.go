package repository

import (
	"context"
	"database/sql"
	"fmt"
)

// TrajectoryScrobbleRow is a lightweight projection for lifecycle & momentum analysis.
type TrajectoryScrobbleRow struct {
	RawArtist string
	RawTitle  string
	PlayedAt  int64
}

// TrajectoryRepository streams scrobble history for trajectory calculations.
type TrajectoryRepository interface {
	StreamAllScrobbles(ctx context.Context, fn func(row TrajectoryScrobbleRow) error) error
}

var _ TrajectoryRepository = (*sqlTrajectoryRepository)(nil)

type sqlTrajectoryRepository struct {
	db *sql.DB
}

func NewTrajectoryRepository(db *sql.DB) TrajectoryRepository {
	return &sqlTrajectoryRepository{db: db}
}

func (r *sqlTrajectoryRepository) StreamAllScrobbles(ctx context.Context, fn func(row TrajectoryScrobbleRow) error) error {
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
		return fmt.Errorf("failed to query scrobble logs for trajectory: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var row TrajectoryScrobbleRow
		if err := rows.Scan(&row.RawArtist, &row.RawTitle, &row.PlayedAt); err != nil {
			return fmt.Errorf("failed to scan trajectory scrobble row: %w", err)
		}
		if err := fn(row); err != nil {
			return err
		}
	}
	return rows.Err()
}
