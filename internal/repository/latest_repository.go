package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
)

// LatestRepository defines queries for the most recently played entities.
type LatestRepository interface {
	// GetAllArtistLastPlayed fetches the latest play timestamp per unique raw_artist
	// without SQL LIMIT so artist alias variants can be merged accurately in the service layer.
	GetAllArtistLastPlayed(ctx context.Context) ([]model.LatestItem, error)
	// GetAllAlbumLastPlayed fetches the latest play timestamp per unique (album, artist)
	// without SQL LIMIT so artist alias variants can be merged accurately in the service layer.
	GetAllAlbumLastPlayed(ctx context.Context) ([]model.LatestItem, error)
	// GetAllTrackLastPlayed fetches the latest play timestamp per unique (artist, title)
	// without SQL LIMIT so alias variants can be merged accurately in the service layer.
	GetAllTrackLastPlayed(ctx context.Context) ([]model.LatestItem, error)
}

var _ LatestRepository = (*sqlLatestRepository)(nil)

type sqlLatestRepository struct {
	db *sql.DB
}

// NewLatestRepository creates a *sql.DB-backed LatestRepository implementation (SQLite/Turso).
func NewLatestRepository(db *sql.DB) LatestRepository {
	return &sqlLatestRepository{db: db}
}

func (r *sqlLatestRepository) GetAllArtistLastPlayed(ctx context.Context) ([]model.LatestItem, error) {
	const query = `
		SELECT MIN(TRIM(raw_artist)), '', MAX(played_at) AS last_played
		FROM scrobble_logs
		WHERE TRIM(raw_artist) != ''
		GROUP BY LOWER(TRIM(raw_artist))
	`
	return r.queryLatestItems(ctx, query)
}

func (r *sqlLatestRepository) GetAllAlbumLastPlayed(ctx context.Context) ([]model.LatestItem, error) {
	const query = `
		SELECT MIN(TRIM(raw_album)), MIN(TRIM(raw_artist)), MAX(played_at) AS last_played
		FROM scrobble_logs
		WHERE raw_album IS NOT NULL AND TRIM(raw_album) != ''
		GROUP BY LOWER(TRIM(raw_album)), LOWER(TRIM(raw_artist))
	`
	return r.queryLatestItems(ctx, query)
}

func (r *sqlLatestRepository) GetAllTrackLastPlayed(ctx context.Context) ([]model.LatestItem, error) {
	const query = `
		SELECT MIN(TRIM(raw_title)), MIN(TRIM(raw_artist)), MAX(played_at) AS last_played
		FROM scrobble_logs
		WHERE TRIM(raw_title) != ''
		GROUP BY LOWER(TRIM(raw_title)), LOWER(TRIM(raw_artist))
	`
	return r.queryLatestItems(ctx, query)
}

func (r *sqlLatestRepository) queryLatestItems(ctx context.Context, query string, args ...any) ([]model.LatestItem, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query latest items: %w", err)
	}
	defer rows.Close()

	var items []model.LatestItem
	for rows.Next() {
		var name, detail string
		var epoch int64
		if err := rows.Scan(&name, &detail, &epoch); err != nil {
			return nil, fmt.Errorf("failed to read latest item row: %w", err)
		}
		items = append(items, model.LatestItem{
			Name:     name,
			Detail:   detail,
			PlayedAt: time.Unix(epoch, 0).Local(),
		})
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating latest items: %w", err)
	}

	return items, nil
}
