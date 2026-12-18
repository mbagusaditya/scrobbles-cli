package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
)

// TopRepository provides top-ranked aggregation queries for tracks, artists, and albums.
type TopRepository interface {
	// FetchTrackCounts retrieves play counts per (title, artist) within the time range
	// without SQL LIMIT so alias variants can be merged in the service layer.
	FetchTrackCounts(ctx context.Context, from, to time.Time) ([]model.TopItem, error)
	// FetchArtistCounts retrieves unpaginated play counts per artist so artist alias variants
	// can be merged in the service layer.
	FetchArtistCounts(ctx context.Context, from, to time.Time) ([]model.TopItem, error)
	FetchTopAlbums(ctx context.Context, from, to time.Time, limit int, reverse bool) ([]model.TopItem, error)
}

var _ TopRepository = (*sqlTopRepository)(nil)

type sqlTopRepository struct {
	db *sql.DB
}

func NewTopRepository(db *sql.DB) TopRepository {
	return &sqlTopRepository{db: db}
}

func (r *sqlTopRepository) FetchTrackCounts(ctx context.Context, from, to time.Time) ([]model.TopItem, error) {
	whereClause, args := buildTopWhere([]string{"TRIM(COALESCE(sl.raw_title, t.title, '')) != ''"}, from, to)

	query := fmt.Sprintf(`
		SELECT
			MIN(TRIM(COALESCE(sl.raw_title, t.title, ''))),
			MIN(TRIM(COALESCE(sl.raw_artist, a.name, ''))),
			COUNT(*) AS play_count
		FROM scrobble_logs sl
		LEFT JOIN tracks t ON t.id = sl.track_id
		LEFT JOIN artists a ON a.id = t.artist_id
		%s
		GROUP BY LOWER(TRIM(COALESCE(sl.raw_title, t.title, ''))), LOWER(TRIM(COALESCE(sl.raw_artist, a.name, '')))
	`, whereClause)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query top tracks: %w", err)
	}
	defer rows.Close()

	var results []model.TopItem
	for rows.Next() {
		var item model.TopItem
		if err := rows.Scan(&item.Name, &item.Detail, &item.Count); err != nil {
			return nil, fmt.Errorf("failed to read top tracks row: %w", err)
		}
		results = append(results, item)
	}
	return results, rows.Err()
}

func (r *sqlTopRepository) FetchArtistCounts(ctx context.Context, from, to time.Time) ([]model.TopItem, error) {
	whereClause, args := buildTopWhere([]string{"TRIM(COALESCE(sl.raw_artist, a.name, '')) != ''"}, from, to)

	query := fmt.Sprintf(`
		SELECT
			MIN(TRIM(COALESCE(sl.raw_artist, a.name, ''))),
			COUNT(*) AS play_count
		FROM scrobble_logs sl
		LEFT JOIN tracks t ON t.id = sl.track_id
		LEFT JOIN artists a ON a.id = t.artist_id
		%s
		GROUP BY LOWER(TRIM(COALESCE(sl.raw_artist, a.name, '')))
	`, whereClause)

	return r.queryTopPairs(ctx, query, args...)
}

func (r *sqlTopRepository) FetchTopAlbums(ctx context.Context, from, to time.Time, limit int, reverse bool) ([]model.TopItem, error) {
	whereClause, args := buildTopWhere([]string{"sl.raw_album IS NOT NULL", "TRIM(sl.raw_album) != ''"}, from, to)

	orderDir := "DESC"
	if reverse {
		orderDir = "ASC"
	}

	query := fmt.Sprintf(`
		SELECT MIN(TRIM(sl.raw_album)), COUNT(*) AS play_count
		FROM scrobble_logs sl
		%s
		GROUP BY LOWER(TRIM(sl.raw_album))
		ORDER BY play_count %s, MIN(TRIM(sl.raw_album)) COLLATE NOCASE ASC
		LIMIT ?
	`, whereClause, orderDir)

	args = append(args, limit)
	return r.queryTopPairs(ctx, query, args...)
}

func (r *sqlTopRepository) queryTopPairs(ctx context.Context, query string, args ...any) ([]model.TopItem, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query top items: %w", err)
	}
	defer rows.Close()

	var results []model.TopItem
	for rows.Next() {
		var item model.TopItem
		if err := rows.Scan(&item.Name, &item.Count); err != nil {
			return nil, fmt.Errorf("failed to read top items row: %w", err)
		}
		results = append(results, item)
	}
	return results, rows.Err()
}

func buildTopWhere(baseConds []string, from, to time.Time) (string, []any) {
	conds := append([]string{}, baseConds...)
	var args []any

	if !from.IsZero() {
		conds = append(conds, "sl.played_at >= ?")
		args = append(args, from.Unix())
	}
	if !to.IsZero() {
		conds = append(conds, "sl.played_at <= ?")
		args = append(args, to.Unix())
	}

	if len(conds) == 0 {
		return "", nil
	}
	return "WHERE " + strings.Join(conds, " AND "), args
}
