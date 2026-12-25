package repository

import (
	"context"
	"database/sql"
	"fmt"
)

// RawEntityPlay holds unmerged play count and timestamp bounds for a track or artist.
type RawEntityPlay struct {
	Name        string
	Detail      string
	TotalPlays  int
	FirstPlayed int64
	LastPlayed  int64
}

// OverdueRepository fetches unmerged entity play summaries so alias merging runs in the service layer.
type OverdueRepository interface {
	FetchTrackPlaySummaries(ctx context.Context) ([]RawEntityPlay, error)
	FetchArtistPlaySummaries(ctx context.Context) ([]RawEntityPlay, error)
}

var _ OverdueRepository = (*sqlOverdueRepository)(nil)

type sqlOverdueRepository struct {
	db *sql.DB
}

func NewOverdueRepository(db *sql.DB) OverdueRepository {
	return &sqlOverdueRepository{db: db}
}

func (r *sqlOverdueRepository) FetchTrackPlaySummaries(ctx context.Context) ([]RawEntityPlay, error) {
	const query = `
		SELECT
			MIN(TRIM(COALESCE(sl.raw_title, t.title, ''))),
			MIN(TRIM(COALESCE(sl.raw_artist, a.name, ''))),
			COUNT(*) AS play_count,
			MIN(sl.played_at) AS first_played,
			MAX(sl.played_at) AS last_played
		FROM scrobble_logs sl
		LEFT JOIN tracks t ON t.id = sl.track_id
		LEFT JOIN artists a ON a.id = t.artist_id
		WHERE TRIM(COALESCE(sl.raw_title, t.title, '')) != ''
		GROUP BY LOWER(TRIM(COALESCE(sl.raw_title, t.title, ''))), LOWER(TRIM(COALESCE(sl.raw_artist, a.name, '')))
	`
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query track play summaries: %w", err)
	}
	defer rows.Close()

	var results []RawEntityPlay
	for rows.Next() {
		var row RawEntityPlay
		if err := rows.Scan(&row.Name, &row.Detail, &row.TotalPlays, &row.FirstPlayed, &row.LastPlayed); err != nil {
			return nil, fmt.Errorf("failed to scan track play summary: %w", err)
		}
		results = append(results, row)
	}
	return results, rows.Err()
}

func (r *sqlOverdueRepository) FetchArtistPlaySummaries(ctx context.Context) ([]RawEntityPlay, error) {
	const query = `
		SELECT
			MIN(TRIM(COALESCE(sl.raw_artist, a.name, ''))),
			COUNT(*) AS play_count,
			MIN(sl.played_at) AS first_played,
			MAX(sl.played_at) AS last_played
		FROM scrobble_logs sl
		LEFT JOIN tracks t ON t.id = sl.track_id
		LEFT JOIN artists a ON a.id = t.artist_id
		WHERE TRIM(COALESCE(sl.raw_artist, a.name, '')) != ''
		GROUP BY LOWER(TRIM(COALESCE(sl.raw_artist, a.name, '')))
	`
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query artist play summaries: %w", err)
	}
	defer rows.Close()

	var results []RawEntityPlay
	for rows.Next() {
		var row RawEntityPlay
		if err := rows.Scan(&row.Name, &row.TotalPlays, &row.FirstPlayed, &row.LastPlayed); err != nil {
			return nil, fmt.Errorf("failed to scan artist play summary: %w", err)
		}
		results = append(results, row)
	}
	return results, rows.Err()
}
