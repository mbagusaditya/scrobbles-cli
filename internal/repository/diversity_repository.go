package repository

import (
	"context"
	"database/sql"
	"fmt"
)

// RawDiversityPlay holds a minimal scrobble projection for alias-aware diversity aggregation.
type RawDiversityPlay struct {
	Artist   string
	Title    string
	PlayedAt int64
}

// DiversityRepository streams minimal scrobble projections so alias merging and
// first-ever discovery timestamps are evaluated accurately with constant memory.
type DiversityRepository interface {
	StreamAllPlaysForDiversity(ctx context.Context, fn func(RawDiversityPlay) error) error
}

var _ DiversityRepository = (*sqlDiversityRepository)(nil)

type sqlDiversityRepository struct {
	db *sql.DB
}

func NewDiversityRepository(db *sql.DB) DiversityRepository {
	return &sqlDiversityRepository{db: db}
}

func (r *sqlDiversityRepository) StreamAllPlaysForDiversity(ctx context.Context, fn func(RawDiversityPlay) error) error {
	const query = `
		SELECT
			TRIM(COALESCE(sl.raw_artist, a.name, '')),
			TRIM(COALESCE(sl.raw_title, t.title, '')),
			sl.played_at
		FROM scrobble_logs sl
		LEFT JOIN tracks t ON t.id = sl.track_id
		LEFT JOIN artists a ON a.id = t.artist_id
		WHERE TRIM(COALESCE(sl.raw_title, t.title, '')) != ''
		   OR TRIM(COALESCE(sl.raw_artist, a.name, '')) != ''
	`
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return fmt.Errorf("failed to query plays for diversity: %w", err)
	}
	defer rows.Close()

	var row RawDiversityPlay
	for rows.Next() {
		if err := rows.Scan(&row.Artist, &row.Title, &row.PlayedAt); err != nil {
			return fmt.Errorf("failed to scan diversity play: %w", err)
		}
		if err := fn(row); err != nil {
			return err
		}
	}
	return rows.Err()
}
