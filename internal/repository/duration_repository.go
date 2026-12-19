package repository

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
)

// DurationRepository handles inspection and manual updates of track durations.
type DurationRepository interface {
	ListMissingActive(ctx context.Context) ([]model.DurationTrack, error)
	ListAllActive(ctx context.Context) ([]model.DurationTrack, error)
	FindExact(ctx context.Context, title, artist string) ([]model.DurationTrack, error)
	FindByID(ctx context.Context, id string) (*model.DurationTrack, error)
	SetDurationByID(ctx context.Context, id string, durationMs sql.NullInt64) error
}

var _ DurationRepository = (*sqlDurationRepository)(nil)

type sqlDurationRepository struct {
	db *sql.DB
}

func NewDurationRepository(db *sql.DB) DurationRepository {
	return &sqlDurationRepository{db: db}
}

func (r *sqlDurationRepository) ListMissingActive(ctx context.Context) ([]model.DurationTrack, error) {
	const query = `
		SELECT t.id, a.name, t.title, COALESCE(t.album_name, ''), t.duration_ms
		FROM tracks t
		JOIN artists a ON a.id = t.artist_id
		WHERE (t.duration_ms IS NULL OR t.duration_ms <= 0)
		  AND EXISTS (SELECT 1 FROM scrobble_logs sl WHERE sl.track_id = t.id)
		ORDER BY a.name ASC, t.title ASC, t.album_name ASC
	`
	return r.queryTracks(ctx, query)
}

func (r *sqlDurationRepository) ListAllActive(ctx context.Context) ([]model.DurationTrack, error) {
	const query = `
		SELECT t.id, a.name, t.title, COALESCE(t.album_name, ''), t.duration_ms
		FROM tracks t
		JOIN artists a ON a.id = t.artist_id
		WHERE EXISTS (SELECT 1 FROM scrobble_logs sl WHERE sl.track_id = t.id)
		ORDER BY a.name ASC, t.title ASC, t.album_name ASC
	`
	return r.queryTracks(ctx, query)
}

func (r *sqlDurationRepository) FindExact(ctx context.Context, title, artist string) ([]model.DurationTrack, error) {
	if artist != "" {
		const query = `
			SELECT t.id, a.name, t.title, COALESCE(t.album_name, ''), t.duration_ms
			FROM tracks t
			JOIN artists a ON a.id = t.artist_id
			WHERE t.title = ? AND a.name = ?
			ORDER BY a.name ASC, t.album_name ASC
		`
		return r.queryTracks(ctx, query, title, artist)
	}
	const query = `
		SELECT t.id, a.name, t.title, COALESCE(t.album_name, ''), t.duration_ms
		FROM tracks t
		JOIN artists a ON a.id = t.artist_id
		WHERE t.title = ?
		ORDER BY a.name ASC, t.album_name ASC
	`
	return r.queryTracks(ctx, query, title)
}

func (r *sqlDurationRepository) FindByID(ctx context.Context, id string) (*model.DurationTrack, error) {
	const query = `
		SELECT t.id, a.name, t.title, COALESCE(t.album_name, ''), t.duration_ms
		FROM tracks t
		JOIN artists a ON a.id = t.artist_id
		WHERE t.id = ?
	`
	var t model.DurationTrack
	var dur sql.NullInt64
	err := r.db.QueryRowContext(ctx, query, id).Scan(&t.ID, &t.ArtistName, &t.Title, &t.AlbumName, &dur)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to find track by id %q: %w", id, err)
	}
	t.DurationMs = dur.Int64
	t.HasDur = dur.Valid
	return &t, nil
}

func (r *sqlDurationRepository) SetDurationByID(ctx context.Context, id string, durationMs sql.NullInt64) error {
	const query = `UPDATE tracks SET duration_ms = ? WHERE id = ?`
	res, err := r.db.ExecContext(ctx, query, durationMs, id)
	if err != nil {
		return fmt.Errorf("failed to update duration_ms for track %q: %w", id, err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to read rows affected: %w", err)
	}
	if affected == 0 {
		return fmt.Errorf("track %q not found", id)
	}
	return nil
}

func (r *sqlDurationRepository) queryTracks(ctx context.Context, query string, args ...any) ([]model.DurationTrack, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query tracks: %w", err)
	}
	defer rows.Close()

	var results []model.DurationTrack
	for rows.Next() {
		var t model.DurationTrack
		var dur sql.NullInt64
		if err := rows.Scan(&t.ID, &t.ArtistName, &t.Title, &t.AlbumName, &dur); err != nil {
			return nil, fmt.Errorf("failed to scan track row: %w", err)
		}
		t.DurationMs = dur.Int64
		t.HasDur = dur.Valid
		results = append(results, t)
	}
	return results, rows.Err()
}
