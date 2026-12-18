package repository

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
)

// AliasSuggestRepository reads grouped playcount aggregates from local SQLite
// to detect candidate duplicate artist and track names.
type AliasSuggestRepository struct {
	db *sql.DB
}

func NewAliasSuggestRepository(db *sql.DB) *AliasSuggestRepository {
	return &AliasSuggestRepository{db: db}
}

// ListArtistPlayCounts returns all distinct artist names ordered by playcount descending.
func (r *AliasSuggestRepository) ListArtistPlayCounts(ctx context.Context) ([]model.ArtistPlayCount, error) {
	const query = `
		SELECT
			COALESCE(sl.raw_artist, a.name, '') AS artist_name,
			COUNT(*) AS plays
		FROM scrobble_logs sl
		LEFT JOIN tracks t ON t.id = sl.track_id
		LEFT JOIN artists a ON a.id = t.artist_id
		WHERE TRIM(COALESCE(sl.raw_artist, a.name, '')) != ''
		GROUP BY artist_name
		ORDER BY plays DESC, artist_name COLLATE NOCASE ASC;
	`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list artist play counts: %w", err)
	}
	defer rows.Close()

	var results []model.ArtistPlayCount
	for rows.Next() {
		var item model.ArtistPlayCount
		if err := rows.Scan(&item.Name, &item.Plays); err != nil {
			return nil, fmt.Errorf("scan artist play count: %w", err)
		}
		results = append(results, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate artist play counts: %w", err)
	}

	return results, nil
}

// ListTrackPlayCounts returns distinct artist/title pairs with playcounts and max known duration.
func (r *AliasSuggestRepository) ListTrackPlayCounts(ctx context.Context) ([]model.TrackPlayCount, error) {
	const query = `
		SELECT
			COALESCE(l.raw_artist, a.name, '') AS artist_name,
			COALESCE(l.raw_title, t.title, '') AS track_title,
			COUNT(*) AS plays,
			COALESCE(MAX(t.duration_ms), 0) AS duration_ms
		FROM scrobble_logs l
		LEFT JOIN tracks t ON t.id = l.track_id
		LEFT JOIN artists a ON a.id = t.artist_id
		WHERE TRIM(COALESCE(l.raw_artist, a.name, '')) != ''
		  AND TRIM(COALESCE(l.raw_title, t.title, '')) != ''
		GROUP BY artist_name, track_title
		ORDER BY plays DESC, artist_name COLLATE NOCASE ASC, track_title COLLATE NOCASE ASC;
	`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list track play counts: %w", err)
	}
	defer rows.Close()

	var results []model.TrackPlayCount
	for rows.Next() {
		var item model.TrackPlayCount
		if err := rows.Scan(&item.Artist, &item.Title, &item.Plays, &item.DurationMs); err != nil {
			return nil, fmt.Errorf("scan track play count: %w", err)
		}
		results = append(results, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate track play counts: %w", err)
	}

	return results, nil
}
