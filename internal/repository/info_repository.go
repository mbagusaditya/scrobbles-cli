package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// EntityPlayStats holds personal listening summary metrics for an entity
// alongside total library scrobbles in the same time period.
type EntityPlayStats struct {
	UserPlays       int
	TotalLibrary    int
	ActiveDays      int
	ResolvedCount   int
	UnresolvedCount int
	FirstHeard      time.Time
	LastHeard       time.Time
}

// EntityPlaytimeStats holds summed playtime (in seconds) and duration coverage.
type EntityPlaytimeStats struct {
	TotalPlaytimeSec int64
	TracksWithDur    int
	TracksTotal      int
}

// LocalArtistMeta holds master metadata stored in the local artists table.
type LocalArtistMeta struct {
	MBID     string
	ImageURL string
}

// LocalTrackMeta holds master metadata stored in the local tracks table.
type LocalTrackMeta struct {
	AlbumName  string
	DurationMs int64
	CoverURL   string
}

// LocalAlbumMeta holds master metadata discovered locally for an album.
type LocalAlbumMeta struct {
	CoverURL string
}

// InfoRepository defines local-only play stats, master metadata, and artist discovery
// queries for the info subcommands (track, artist, album).
type InfoRepository interface {
	GetArtistPlayStats(ctx context.Context, artistVariants []string, from, to time.Time) (*EntityPlayStats, error)
	GetArtistStatsWithPlaytime(ctx context.Context, artistVariants []string, from, to time.Time) (*EntityPlayStats, *EntityPlaytimeStats, error)
	GetTrackPlayStats(ctx context.Context, artistVariants []string, titleVariants []string, from, to time.Time) (*EntityPlayStats, error)
	GetAlbumPlayStats(ctx context.Context, artistVariants []string, album string, from, to time.Time) (*EntityPlayStats, error)
	GetArtistPlaytimeStats(ctx context.Context, artistVariants []string, from, to time.Time) (*EntityPlaytimeStats, error)
	GetArtistRankOverall(ctx context.Context, artistVariants []string, from, to time.Time) (int, error)
	GetTrackRankOverall(ctx context.Context, artistVariants []string, titleVariants []string, from, to time.Time) (int, error)
	GetTrackRankInArtist(ctx context.Context, artistVariants []string, titleVariants []string, from, to time.Time) (int, error)
	GetLocalArtistMetadata(ctx context.Context, artistVariants []string) (*LocalArtistMeta, error)
	GetLocalTrackMetadata(ctx context.Context, artistVariants []string, titleVariants []string) (*LocalTrackMeta, error)
	GetLocalAlbumMetadata(ctx context.Context, artistVariants []string, album string) (*LocalAlbumMeta, error)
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

	expr, args := buildInClause("COALESCE(sl.raw_artist, a.name)", artistVariants)
	return r.queryEntityStats(ctx, expr, args, from, to)
}

// GetArtistStatsWithPlaytime fetches both EntityPlayStats and EntityPlaytimeStats
// in a single pass over scrobble_logs.
func (r *sqlInfoRepository) GetArtistStatsWithPlaytime(ctx context.Context, artistVariants []string, from, to time.Time) (*EntityPlayStats, *EntityPlaytimeStats, error) {
	if len(artistVariants) == 0 {
		return &EntityPlayStats{}, &EntityPlaytimeStats{}, nil
	}

	matchExpr, matchArgs := buildInClause("COALESCE(sl.raw_artist, a.name)", artistVariants)
	var timeConds []string
	var timeArgs []any

	if !from.IsZero() {
		timeConds = append(timeConds, "sl.played_at >= ?")
		timeArgs = append(timeArgs, from.Unix())
	}
	if !to.IsZero() {
		timeConds = append(timeConds, "sl.played_at <= ?")
		timeArgs = append(timeArgs, to.Unix())
	}

	whereClause := ""
	if len(timeConds) > 0 {
		whereClause = "WHERE " + strings.Join(timeConds, " AND ")
	}

	query := fmt.Sprintf(`
		SELECT
			COUNT(*) AS total_lib,
			COALESCE(SUM(is_match), 0) AS user_plays,
			COALESCE(SUM(CASE WHEN is_match = 1 AND is_resolved = 1 THEN 1 ELSE 0 END), 0) AS resolved_count,
			COUNT(DISTINCT CASE WHEN is_match = 1 THEN date(played_at, 'unixepoch', 'localtime') END) AS active_days,
			MIN(CASE WHEN is_match = 1 THEN played_at END) AS min_played,
			MAX(CASE WHEN is_match = 1 THEN played_at END) AS max_played,
			COALESCE(SUM(CASE WHEN is_match = 1 AND duration_ms > 0 THEN duration_ms ELSE 0 END), 0) / 1000 AS total_playtime_sec,
			COUNT(DISTINCT CASE WHEN is_match = 1 AND duration_ms > 0 THEN title_key END) AS tracks_with_dur,
			COUNT(DISTINCT CASE WHEN is_match = 1 THEN title_key END) AS tracks_total
		FROM (
			SELECT
				sl.played_at,
				CASE WHEN sl.track_id IS NOT NULL THEN 1 ELSE 0 END AS is_resolved,
				CASE WHEN %s THEN 1 ELSE 0 END AS is_match,
				COALESCE(t.duration_ms, 0) AS duration_ms,
				LOWER(TRIM(COALESCE(sl.raw_title, t.title, ''))) AS title_key
			FROM scrobble_logs sl
			LEFT JOIN tracks t ON t.id = sl.track_id
			LEFT JOIN artists a ON a.id = t.artist_id
			%s
		)
	`, matchExpr, whereClause)

	args := make([]any, 0, len(matchArgs)+len(timeArgs))
	args = append(args, matchArgs...)
	args = append(args, timeArgs...)

	var totalLib, userPlays, resolvedCount, activeDays int
	var minPlayed, maxPlayed sql.NullInt64
	var playtime EntityPlaytimeStats

	if err := r.db.QueryRowContext(ctx, query, args...).Scan(
		&totalLib,
		&userPlays,
		&resolvedCount,
		&activeDays,
		&minPlayed,
		&maxPlayed,
		&playtime.TotalPlaytimeSec,
		&playtime.TracksWithDur,
		&playtime.TracksTotal,
	); err != nil {
		return nil, nil, fmt.Errorf("failed to query artist stats and playtime: %w", err)
	}

	stats := &EntityPlayStats{
		UserPlays:       userPlays,
		TotalLibrary:    totalLib,
		ActiveDays:      activeDays,
		ResolvedCount:   resolvedCount,
		UnresolvedCount: userPlays - resolvedCount,
	}
	if minPlayed.Valid {
		stats.FirstHeard = time.Unix(minPlayed.Int64, 0).Local()
	}
	if maxPlayed.Valid {
		stats.LastHeard = time.Unix(maxPlayed.Int64, 0).Local()
	}

	return stats, &playtime, nil
}

func (r *sqlInfoRepository) GetTrackPlayStats(ctx context.Context, artistVariants []string, titleVariants []string, from, to time.Time) (*EntityPlayStats, error) {
	if len(titleVariants) == 0 {
		return &EntityPlayStats{}, nil
	}

	titleExpr, titleArgs := buildInClause("COALESCE(sl.raw_title, t.title)", titleVariants)
	conditions := []string{titleExpr}
	args := append([]any{}, titleArgs...)

	if len(artistVariants) > 0 {
		artistExpr, artistArgs := buildInClause("COALESCE(sl.raw_artist, a.name)", artistVariants)
		conditions = append(conditions, artistExpr)
		args = append(args, artistArgs...)
	}

	return r.queryEntityStats(ctx, strings.Join(conditions, " AND "), args, from, to)
}

func (r *sqlInfoRepository) GetAlbumPlayStats(ctx context.Context, artistVariants []string, album string, from, to time.Time) (*EntityPlayStats, error) {
	conditions := []string{"sl.raw_album = ? COLLATE NOCASE"}
	args := []any{album}

	if len(artistVariants) > 0 {
		artistExpr, artistArgs := buildInClause("COALESCE(sl.raw_artist, a.name)", artistVariants)
		conditions = append(conditions, artistExpr)
		args = append(args, artistArgs...)
	}

	return r.queryEntityStats(ctx, strings.Join(conditions, " AND "), args, from, to)
}

func (r *sqlInfoRepository) GetArtistPlaytimeStats(ctx context.Context, artistVariants []string, from, to time.Time) (*EntityPlaytimeStats, error) {
	if len(artistVariants) == 0 {
		return &EntityPlaytimeStats{}, nil
	}

	artistExpr, args := buildInClause("COALESCE(sl.raw_artist, a.name)", artistVariants)
	conds := []string{artistExpr}
	if !from.IsZero() {
		conds = append(conds, "sl.played_at >= ?")
		args = append(args, from.Unix())
	}
	if !to.IsZero() {
		conds = append(conds, "sl.played_at <= ?")
		args = append(args, to.Unix())
	}

	query := fmt.Sprintf(`
		SELECT
			COALESCE(SUM(CASE WHEN t.duration_ms > 0 THEN t.duration_ms ELSE 0 END), 0) / 1000,
			COUNT(DISTINCT CASE WHEN t.duration_ms > 0 THEN LOWER(TRIM(COALESCE(sl.raw_title, t.title))) END),
			COUNT(DISTINCT LOWER(TRIM(COALESCE(sl.raw_title, t.title))))
		FROM scrobble_logs sl
		LEFT JOIN tracks t ON t.id = sl.track_id
		LEFT JOIN artists a ON a.id = t.artist_id
		WHERE %s
	`, strings.Join(conds, " AND "))

	var out EntityPlaytimeStats
	if err := r.db.QueryRowContext(ctx, query, args...).Scan(
		&out.TotalPlaytimeSec,
		&out.TracksWithDur,
		&out.TracksTotal,
	); err != nil {
		return nil, fmt.Errorf("failed to query artist playtime stats: %w", err)
	}
	return &out, nil
}

func (r *sqlInfoRepository) GetArtistRankOverall(ctx context.Context, artistVariants []string, from, to time.Time) (int, error) {
	if len(artistVariants) == 0 {
		return 0, nil
	}

	var timeConds []string
	var timeArgs []any
	if !from.IsZero() {
		timeConds = append(timeConds, "sl.played_at >= ?")
		timeArgs = append(timeArgs, from.Unix())
	}
	if !to.IsZero() {
		timeConds = append(timeConds, "sl.played_at <= ?")
		timeArgs = append(timeArgs, to.Unix())
	}
	whereClause := ""
	if len(timeConds) > 0 {
		whereClause = "WHERE " + strings.Join(timeConds, " AND ")
	}

	matchExpr, matchArgs := buildInClause("artist_name", artistVariants)
	query := fmt.Sprintf(`
		WITH artist_plays AS (
			SELECT
				LOWER(TRIM(COALESCE(sl.raw_artist, a.name, ''))) AS artist_key,
				MIN(TRIM(COALESCE(sl.raw_artist, a.name, ''))) AS artist_name,
				COUNT(*) AS plays
			FROM scrobble_logs sl
			LEFT JOIN tracks t ON t.id = sl.track_id
			LEFT JOIN artists a ON a.id = t.artist_id
			%s
			GROUP BY artist_key
			HAVING artist_key != ''
		),
		ranked AS (
			SELECT
				artist_name,
				RANK() OVER (ORDER BY plays DESC) AS rnk
			FROM artist_plays
		)
		SELECT MIN(rnk) FROM ranked WHERE %s
	`, whereClause, matchExpr)

	args := append(timeArgs, matchArgs...)
	var rnk sql.NullInt64
	if err := r.db.QueryRowContext(ctx, query, args...).Scan(&rnk); err != nil {
		return 0, fmt.Errorf("failed to query artist rank: %w", err)
	}
	if !rnk.Valid {
		return 0, nil
	}
	return int(rnk.Int64), nil
}

func (r *sqlInfoRepository) GetTrackRankOverall(ctx context.Context, artistVariants []string, titleVariants []string, from, to time.Time) (int, error) {
	if len(titleVariants) == 0 {
		return 0, nil
	}

	var timeConds []string
	var timeArgs []any
	if !from.IsZero() {
		timeConds = append(timeConds, "sl.played_at >= ?")
		timeArgs = append(timeArgs, from.Unix())
	}
	if !to.IsZero() {
		timeConds = append(timeConds, "sl.played_at <= ?")
		timeArgs = append(timeArgs, to.Unix())
	}
	whereClause := ""
	if len(timeConds) > 0 {
		whereClause = "WHERE " + strings.Join(timeConds, " AND ")
	}

	titleExpr, titleArgs := buildInClause("title_name", titleVariants)
	conds := []string{titleExpr}
	matchArgs := append([]any{}, titleArgs...)
	if len(artistVariants) > 0 {
		artistExpr, artistArgs := buildInClause("artist_name", artistVariants)
		conds = append(conds, artistExpr)
		matchArgs = append(matchArgs, artistArgs...)
	}

	query := fmt.Sprintf(`
		WITH track_plays AS (
			SELECT
				LOWER(TRIM(COALESCE(sl.raw_artist, a.name, ''))) AS artist_key,
				LOWER(TRIM(COALESCE(sl.raw_title, t.title, ''))) AS title_key,
				MIN(TRIM(COALESCE(sl.raw_artist, a.name, ''))) AS artist_name,
				MIN(TRIM(COALESCE(sl.raw_title, t.title, ''))) AS title_name,
				COUNT(*) AS plays
			FROM scrobble_logs sl
			LEFT JOIN tracks t ON t.id = sl.track_id
			LEFT JOIN artists a ON a.id = t.artist_id
			%s
			GROUP BY artist_key, title_key
			HAVING title_key != ''
		),
		ranked AS (
			SELECT
				artist_name,
				title_name,
				RANK() OVER (ORDER BY plays DESC) AS rnk
			FROM track_plays
		)
		SELECT MIN(rnk) FROM ranked WHERE %s
	`, whereClause, strings.Join(conds, " AND "))

	args := append(timeArgs, matchArgs...)
	var rnk sql.NullInt64
	if err := r.db.QueryRowContext(ctx, query, args...).Scan(&rnk); err != nil {
		return 0, fmt.Errorf("failed to query track overall rank: %w", err)
	}
	if !rnk.Valid {
		return 0, nil
	}
	return int(rnk.Int64), nil
}

func (r *sqlInfoRepository) GetTrackRankInArtist(ctx context.Context, artistVariants []string, titleVariants []string, from, to time.Time) (int, error) {
	if len(titleVariants) == 0 || len(artistVariants) == 0 {
		return 0, nil
	}

	artistExpr, artistArgs := buildInClause("COALESCE(sl.raw_artist, a.name)", artistVariants)
	conds := []string{artistExpr}
	args := append([]any{}, artistArgs...)
	if !from.IsZero() {
		conds = append(conds, "sl.played_at >= ?")
		args = append(args, from.Unix())
	}
	if !to.IsZero() {
		conds = append(conds, "sl.played_at <= ?")
		args = append(args, to.Unix())
	}

	titleExpr, titleArgs := buildInClause("title_name", titleVariants)
	args = append(args, titleArgs...)

	query := fmt.Sprintf(`
		WITH artist_tracks AS (
			SELECT
				LOWER(TRIM(COALESCE(sl.raw_title, t.title, ''))) AS title_key,
				MIN(TRIM(COALESCE(sl.raw_title, t.title, ''))) AS title_name,
				COUNT(*) AS plays
			FROM scrobble_logs sl
			LEFT JOIN tracks t ON t.id = sl.track_id
			LEFT JOIN artists a ON a.id = t.artist_id
			WHERE %s
			GROUP BY title_key
			HAVING title_key != ''
		),
		ranked AS (
			SELECT
				title_name,
				RANK() OVER (ORDER BY plays DESC) AS rnk
			FROM artist_tracks
		)
		SELECT MIN(rnk) FROM ranked WHERE %s
	`, strings.Join(conds, " AND "), titleExpr)

	var rnk sql.NullInt64
	if err := r.db.QueryRowContext(ctx, query, args...).Scan(&rnk); err != nil {
		return 0, fmt.Errorf("failed to query track artist rank: %w", err)
	}
	if !rnk.Valid {
		return 0, nil
	}
	return int(rnk.Int64), nil
}

func (r *sqlInfoRepository) GetLocalArtistMetadata(ctx context.Context, artistVariants []string) (*LocalArtistMeta, error) {
	if len(artistVariants) == 0 {
		return nil, nil
	}

	expr, args := buildInClause("name", artistVariants)
	query := fmt.Sprintf(`
		SELECT COALESCE(mbid, ''), COALESCE(image_url, '')
		FROM artists
		WHERE %s
		ORDER BY (mbid IS NOT NULL AND mbid != '') DESC, (image_url IS NOT NULL AND image_url != '') DESC
		LIMIT 1
	`, expr)

	var meta LocalArtistMeta
	if err := r.db.QueryRowContext(ctx, query, args...).Scan(&meta.MBID, &meta.ImageURL); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to query local artist metadata: %w", err)
	}
	return &meta, nil
}

func (r *sqlInfoRepository) GetLocalTrackMetadata(ctx context.Context, artistVariants []string, titleVariants []string) (*LocalTrackMeta, error) {
	if len(titleVariants) == 0 {
		return nil, nil
	}

	titleExpr, titleArgs := buildInClause("t.title", titleVariants)
	conditions := []string{titleExpr}
	args := append([]any{}, titleArgs...)

	if len(artistVariants) > 0 {
		artistExpr, artistArgs := buildInClause("a.name", artistVariants)
		conditions = append(conditions, artistExpr)
		args = append(args, artistArgs...)
	}

	query := fmt.Sprintf(`
		SELECT COALESCE(t.album_name, ''), COALESCE(t.duration_ms, 0), COALESCE(t.cover_url, '')
		FROM tracks t
		JOIN artists a ON a.id = t.artist_id
		WHERE %s
		ORDER BY (t.duration_ms IS NOT NULL AND t.duration_ms > 0) DESC,
		         (t.cover_url IS NOT NULL AND t.cover_url != '') DESC,
		         (t.album_name IS NOT NULL AND t.album_name != '') DESC
		LIMIT 1
	`, strings.Join(conditions, " AND "))

	var meta LocalTrackMeta
	if err := r.db.QueryRowContext(ctx, query, args...).Scan(&meta.AlbumName, &meta.DurationMs, &meta.CoverURL); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to query local track metadata: %w", err)
	}
	return &meta, nil
}

func (r *sqlInfoRepository) GetLocalAlbumMetadata(ctx context.Context, artistVariants []string, album string) (*LocalAlbumMeta, error) {
	conditions := []string{"t.album_name = ? COLLATE NOCASE"}
	args := []any{album}

	if len(artistVariants) > 0 {
		artistExpr, artistArgs := buildInClause("a.name", artistVariants)
		conditions = append(conditions, artistExpr)
		args = append(args, artistArgs...)
	}

	query := fmt.Sprintf(`
		SELECT COALESCE(t.cover_url, '')
		FROM tracks t
		JOIN artists a ON a.id = t.artist_id
		WHERE %s AND t.cover_url IS NOT NULL AND t.cover_url != ''
		LIMIT 1
	`, strings.Join(conditions, " AND "))

	var meta LocalAlbumMeta
	if err := r.db.QueryRowContext(ctx, query, args...).Scan(&meta.CoverURL); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to query local album metadata: %w", err)
	}
	return &meta, nil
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

func (r *sqlInfoRepository) queryEntityStats(ctx context.Context, matchExpr string, matchArgs []any, from, to time.Time) (*EntityPlayStats, error) {
	var timeConds []string
	var timeArgs []any

	if !from.IsZero() {
		timeConds = append(timeConds, "sl.played_at >= ?")
		timeArgs = append(timeArgs, from.Unix())
	}
	if !to.IsZero() {
		timeConds = append(timeConds, "sl.played_at <= ?")
		timeArgs = append(timeArgs, to.Unix())
	}

	whereClause := ""
	if len(timeConds) > 0 {
		whereClause = "WHERE " + strings.Join(timeConds, " AND ")
	}

	query := fmt.Sprintf(`
		SELECT
			COUNT(*) AS total_lib,
			COALESCE(SUM(is_match), 0) AS user_plays,
			COALESCE(SUM(CASE WHEN is_match = 1 AND is_resolved = 1 THEN 1 ELSE 0 END), 0) AS resolved_count,
			COUNT(DISTINCT CASE WHEN is_match = 1 THEN date(played_at, 'unixepoch', 'localtime') END) AS active_days,
			MIN(CASE WHEN is_match = 1 THEN played_at END) AS min_played,
			MAX(CASE WHEN is_match = 1 THEN played_at END) AS max_played
		FROM (
			SELECT
				sl.played_at,
				CASE WHEN sl.track_id IS NOT NULL THEN 1 ELSE 0 END AS is_resolved,
				CASE WHEN %s THEN 1 ELSE 0 END AS is_match
			FROM scrobble_logs sl
			LEFT JOIN tracks t ON t.id = sl.track_id
			LEFT JOIN artists a ON a.id = t.artist_id
			%s
		)
	`, matchExpr, whereClause)

	args := make([]any, 0, len(matchArgs)+len(timeArgs))
	args = append(args, matchArgs...)
	args = append(args, timeArgs...)

	var totalLib, userPlays, resolvedCount, activeDays int
	var minPlayed, maxPlayed sql.NullInt64

	if err := r.db.QueryRowContext(ctx, query, args...).Scan(
		&totalLib,
		&userPlays,
		&resolvedCount,
		&activeDays,
		&minPlayed,
		&maxPlayed,
	); err != nil {
		return nil, fmt.Errorf("failed to query entity stats: %w", err)
	}

	stats := &EntityPlayStats{
		UserPlays:       userPlays,
		TotalLibrary:    totalLib,
		ActiveDays:      activeDays,
		ResolvedCount:   resolvedCount,
		UnresolvedCount: userPlays - resolvedCount,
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

	expr, args := buildInClause("COALESCE(sl.raw_title, t.title)", titleVariants)
	query := fmt.Sprintf(`
		SELECT DISTINCT COALESCE(sl.raw_artist, a.name) AS artist
		FROM scrobble_logs sl
		LEFT JOIN tracks t ON t.id = sl.track_id
		LEFT JOIN artists a ON a.id = t.artist_id
		WHERE %s AND COALESCE(sl.raw_artist, a.name) IS NOT NULL
	`, expr)

	return r.queryDistinctStrings(ctx, query, args...)
}

func (r *sqlInfoRepository) FindArtistsByAlbum(ctx context.Context, album string) ([]string, error) {
	const query = `
		SELECT DISTINCT COALESCE(sl.raw_artist, a.name) AS artist
		FROM scrobble_logs sl
		LEFT JOIN tracks t ON t.id = sl.track_id
		LEFT JOIN artists a ON a.id = t.artist_id
		WHERE sl.raw_album = ? COLLATE NOCASE
		  AND COALESCE(sl.raw_artist, a.name) IS NOT NULL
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
