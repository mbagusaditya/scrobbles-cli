package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// EntityPlayStats holds personal listening summary metrics for an entity
// alongside total library scrobbles in the same time period.
type EntityPlayStats struct {
	UserPlays    int
	TotalLibrary int
	FirstHeard   time.Time
	LastHeard    time.Time
}

// InfoRepository defines personal play stats and artist discovery queries
// for the info subcommands (track, artist, album).
type InfoRepository interface {
	GetArtistPlayStats(ctx context.Context, artistVariants []string, from, to time.Time) (*EntityPlayStats, error)
	GetTrackPlayStats(ctx context.Context, artistVariants []string, titleVariants []string, from, to time.Time) (*EntityPlayStats, error)
	GetAlbumPlayStats(ctx context.Context, artistVariants []string, album string, from, to time.Time) (*EntityPlayStats, error)
	FindArtistsByTrackTitles(ctx context.Context, titleVariants []string) ([]string, error)
	FindArtistsByAlbum(ctx context.Context, album string) ([]string, error)
}

var _ InfoRepository = (*sqlInfoRepository)(nil)

type sqlInfoRepository struct {
	db *sql.DB
}

// NewInfoRepository creates a *sql.DB-backed InfoRepository implementation (SQLite/Turso).
func NewInfoRepository(db *sql.DB) InfoRepository {
	return &sqlInfoRepository{db: db}
}

func (r *sqlInfoRepository) GetArtistPlayStats(ctx context.Context, artistVariants []string, from, to time.Time) (*EntityPlayStats, error) {
	if len(artistVariants) == 0 {
		return &EntityPlayStats{}, nil
	}

	expr, args := buildInClause("raw_artist", artistVariants)
	return r.queryEntityStats(ctx, expr, args, from, to)
}

func (r *sqlInfoRepository) GetTrackPlayStats(ctx context.Context, artistVariants []string, titleVariants []string, from, to time.Time) (*EntityPlayStats, error) {
	if len(titleVariants) == 0 {
		return &EntityPlayStats{}, nil
	}

	titleExpr, titleArgs := buildInClause("raw_title", titleVariants)
	conditions := []string{titleExpr}
	args := append([]any{}, titleArgs...)

	if len(artistVariants) > 0 {
		artistExpr, artistArgs := buildInClause("raw_artist", artistVariants)
		conditions = append(conditions, artistExpr)
		args = append(args, artistArgs...)
	}

	return r.queryEntityStats(ctx, strings.Join(conditions, " AND "), args, from, to)
}

func (r *sqlInfoRepository) GetAlbumPlayStats(ctx context.Context, artistVariants []string, album string, from, to time.Time) (*EntityPlayStats, error) {
	conditions := []string{"raw_album = ? COLLATE NOCASE"}
	args := []any{album}

	if len(artistVariants) > 0 {
		artistExpr, artistArgs := buildInClause("raw_artist", artistVariants)
		conditions = append(conditions, artistExpr)
		args = append(args, artistArgs...)
	}

	return r.queryEntityStats(ctx, strings.Join(conditions, " AND "), args, from, to)
}

func buildInClause(column string, values []string) (string, []any) {
	placeholders := make([]string, len(values))
	args := make([]any, len(values))
	for i, val := range values {
		placeholders[i] = "?"
		args[i] = val
	}
	return fmt.Sprintf("%s COLLATE NOCASE IN (%s)", column, strings.Join(placeholders, ", ")), args
}

// queryEntityStats executes a single conditional aggregation query (CASE WHEN) to compute
// total library scrobbles and entity metrics in one database round-trip.
func (r *sqlInfoRepository) queryEntityStats(ctx context.Context, matchExpr string, matchArgs []any, from, to time.Time) (*EntityPlayStats, error) {
	var timeConds []string
	var timeArgs []any

	if !from.IsZero() {
		timeConds = append(timeConds, "played_at >= ?")
		timeArgs = append(timeArgs, from.Unix())
	}
	if !to.IsZero() {
		timeConds = append(timeConds, "played_at <= ?")
		timeArgs = append(timeArgs, to.Unix())
	}

	whereClause := ""
	if len(timeConds) > 0 {
		whereClause = "WHERE " + strings.Join(timeConds, " AND ")
	}

	query := fmt.Sprintf(`
		SELECT
			COUNT(*) AS total_lib,
			COALESCE(SUM(CASE WHEN %s THEN 1 ELSE 0 END), 0) AS user_plays,
			MIN(CASE WHEN %s THEN played_at END) AS min_played,
			MAX(CASE WHEN %s THEN played_at END) AS max_played
		FROM scrobble_logs
		%s
	`, matchExpr, matchExpr, matchExpr, whereClause)

	args := make([]any, 0, len(matchArgs)*3+len(timeArgs))
	args = append(args, matchArgs...)
	args = append(args, matchArgs...)
	args = append(args, matchArgs...)
	args = append(args, timeArgs...)

	var totalLib, userPlays int
	var minPlayed, maxPlayed sql.NullInt64

	if err := r.db.QueryRowContext(ctx, query, args...).Scan(&totalLib, &userPlays, &minPlayed, &maxPlayed); err != nil {
		return nil, fmt.Errorf("failed to query entity stats: %w", err)
	}

	stats := &EntityPlayStats{
		UserPlays:    userPlays,
		TotalLibrary: totalLib,
	}
	if minPlayed.Valid {
		stats.FirstHeard = time.Unix(minPlayed.Int64, 0).Local()
	}
	if maxPlayed.Valid {
		stats.LastHeard = time.Unix(maxPlayed.Int64, 0).Local()
	}

	return stats, nil
}

func (r *sqlInfoRepository) FindArtistsByTrackTitles(ctx context.Context, titleVariants []string) ([]string, error) {
	if len(titleVariants) == 0 {
		return nil, nil
	}

	expr, args := buildInClause("raw_title", titleVariants)
	query := fmt.Sprintf(`
		SELECT DISTINCT raw_artist
		FROM scrobble_logs
		WHERE %s
	`, expr)

	return r.queryDistinctStrings(ctx, query, args...)
}

func (r *sqlInfoRepository) FindArtistsByAlbum(ctx context.Context, album string) ([]string, error) {
	const query = `
		SELECT DISTINCT raw_artist
		FROM scrobble_logs
		WHERE raw_album = ? COLLATE NOCASE
	`
	return r.queryDistinctStrings(ctx, query, album)
}

func (r *sqlInfoRepository) queryDistinctStrings(ctx context.Context, query string, args ...any) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []string
	for rows.Next() {
		var val string
		if err := rows.Scan(&val); err != nil {
			return nil, err
		}
		results = append(results, val)
	}

	return results, rows.Err()
}
