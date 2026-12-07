package repository

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
)

// LibraryRepository defines queries for browsing unique catalog entities (artists, albums, tracks).
type LibraryRepository interface {
	// FetchAllArtistCounts retrieves unpaginated raw artist play counts so artist alias variants
	// can be merged in the service layer.
	FetchAllArtistCounts(ctx context.Context) ([]model.LibraryItem, error)
	// FetchAllAlbumCounts retrieves unpaginated raw (album, artist) play counts so artist alias variants
	// can be merged in the service layer.
	FetchAllAlbumCounts(ctx context.Context) ([]model.LibraryItem, error)
	// FetchAllTrackCounts retrieves unpaginated raw (title, artist, play_count) rows
	// so alias variants can be merged in the service layer.
	FetchAllTrackCounts(ctx context.Context) ([]model.LibraryItem, error)
}

var _ LibraryRepository = (*sqlLibraryRepository)(nil)

type sqlLibraryRepository struct {
	db *sql.DB
}

// NewLibraryRepository creates a *sql.DB-backed LibraryRepository implementation (SQLite/Turso).
func NewLibraryRepository(db *sql.DB) LibraryRepository {
	return &sqlLibraryRepository{db: db}
}

func (r *sqlLibraryRepository) FetchAllArtistCounts(ctx context.Context) ([]model.LibraryItem, error) {
	const query = `
		SELECT MIN(TRIM(raw_artist)), COUNT(*) AS play_count
		FROM scrobble_logs
		WHERE TRIM(raw_artist) != ''
		GROUP BY LOWER(TRIM(raw_artist))
	`
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query library artists: %w", err)
	}
	defer rows.Close()

	var items []model.LibraryItem
	for rows.Next() {
		var item model.LibraryItem
		if err := rows.Scan(&item.Name, &item.TotalPlays); err != nil {
			return nil, fmt.Errorf("failed to scan library artist row: %w", err)
		}
		items = append(items, item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating library artists: %w", err)
	}
	return items, nil
}

func (r *sqlLibraryRepository) FetchAllAlbumCounts(ctx context.Context) ([]model.LibraryItem, error) {
	const query = `
		SELECT MIN(TRIM(raw_album)), MIN(TRIM(raw_artist)), COUNT(*) AS play_count
		FROM scrobble_logs
		WHERE raw_album IS NOT NULL AND TRIM(raw_album) != ''
		GROUP BY LOWER(TRIM(raw_album)), LOWER(TRIM(raw_artist))
	`
	return r.scanTrackOrAlbumRows(ctx, query)
}

func (r *sqlLibraryRepository) FetchAllTrackCounts(ctx context.Context) ([]model.LibraryItem, error) {
	const query = `
		SELECT MIN(TRIM(raw_title)), MIN(TRIM(raw_artist)), COUNT(*) AS play_count
		FROM scrobble_logs
		WHERE TRIM(raw_title) != ''
		GROUP BY LOWER(TRIM(raw_title)), LOWER(TRIM(raw_artist))
	`
	return r.scanTrackOrAlbumRows(ctx, query)
}

func (r *sqlLibraryRepository) scanTrackOrAlbumRows(ctx context.Context, query string, args ...any) ([]model.LibraryItem, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query library items: %w", err)
	}
	defer rows.Close()

	var items []model.LibraryItem
	for rows.Next() {
		var item model.LibraryItem
		if err := rows.Scan(&item.Name, &item.Detail, &item.TotalPlays); err != nil {
			return nil, fmt.Errorf("failed to scan library item row: %w", err)
		}
		items = append(items, item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating library items: %w", err)
	}
	return items, nil
}
