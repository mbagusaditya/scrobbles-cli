package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
)

// TrackRepository handles queries and metadata updates on the master tracks table.
type TrackRepository interface {
	FetchMissingDurations(ctx context.Context) ([]model.MissingDurationTrack, error)
	FetchKnownDurations(ctx context.Context) (map[string]int64, error)
	UpdateDuration(ctx context.Context, artist, title string, durationMs int64) error
	FillMissingDuration(ctx context.Context, artist, title string, durationMs int64) error
}

var _ TrackRepository = (*sqlTrackRepository)(nil)

type sqlTrackRepository struct {
	db *sql.DB
}

func NewTrackRepository(db *sql.DB) TrackRepository {
	return &sqlTrackRepository{db: db}
}

func (r *sqlTrackRepository) FetchMissingDurations(ctx context.Context) ([]model.MissingDurationTrack, error) {
	const query = `
		SELECT DISTINCT a.name, t.title
		FROM tracks t
		JOIN artists a ON t.artist_id = a.id
		WHERE (t.duration_ms IS NULL OR t.duration_ms <= 0)
		  AND EXISTS (SELECT 1 FROM scrobble_logs sl WHERE sl.track_id = t.id)
		ORDER BY a.name ASC, t.title ASC
	`
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query tracks missing durations: %w", err)
	}
	defer rows.Close()

	var targets []model.MissingDurationTrack
	for rows.Next() {
		var item model.MissingDurationTrack
		if err := rows.Scan(&item.Artist, &item.Title); err != nil {
			return nil, fmt.Errorf("failed to scan track row: %w", err)
		}
		targets = append(targets, item)
	}
	return targets, rows.Err()
}

func (r *sqlTrackRepository) FetchKnownDurations(ctx context.Context) (map[string]int64, error) {
	const query = `
		SELECT a.name, t.title, MAX(t.duration_ms)
		FROM tracks t
		JOIN artists a ON t.artist_id = a.id
		WHERE t.duration_ms IS NOT NULL AND t.duration_ms > 0
		GROUP BY LOWER(TRIM(a.name)), LOWER(TRIM(t.title))
	`
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query known track durations: %w", err)
	}
	defer rows.Close()

	known := make(map[string]int64)
	for rows.Next() {
		var artist, title string
		var durationMs int64
		if err := rows.Scan(&artist, &title, &durationMs); err != nil {
			return nil, fmt.Errorf("failed to scan known track duration row: %w", err)
		}
		if durationMs > 0 {
			key := strings.ToLower(strings.TrimSpace(artist)) + "\x00" + strings.ToLower(strings.TrimSpace(title))
			known[key] = durationMs
		}
	}
	return known, rows.Err()
}

func (r *sqlTrackRepository) UpdateDuration(ctx context.Context, artist, title string, durationMs int64) error {
	const query = `
		UPDATE tracks
		SET duration_ms = ?
		WHERE title = ?
		  AND artist_id IN (SELECT id FROM artists WHERE name = ?)
	`
	if _, err := r.db.ExecContext(ctx, query, durationMs, title, artist); err != nil {
		return fmt.Errorf("failed to save duration for %q - %q: %w", artist, title, err)
	}
	return nil
}

// FillMissingDuration populates duration_ms only for matching tracks that do not yet have a duration.
func (r *sqlTrackRepository) FillMissingDuration(ctx context.Context, artist, title string, durationMs int64) error {
	if durationMs <= 0 {
		return nil
	}
	const query = `
		UPDATE tracks
		SET duration_ms = ?
		WHERE (duration_ms IS NULL OR duration_ms <= 0)
		  AND LOWER(TRIM(title)) = LOWER(TRIM(?))
		  AND artist_id IN (SELECT id FROM artists WHERE LOWER(TRIM(name)) = LOWER(TRIM(?)))
	`
	if _, err := r.db.ExecContext(ctx, query, durationMs, title, artist); err != nil {
		return fmt.Errorf("failed to backfill duration for %q - %q: %w", artist, title, err)
	}
	return nil
}
