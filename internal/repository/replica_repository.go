package repository

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
)

const (
	inClauseChunkSize    = 200
	fingerprintChunkSize = 250 // 250 tuples * 3 bind params = 750 params (safe under SQLite's 999 limit)
)

// ReplicaRepository provides batched SQL read/write operations on a single database instance
// (either local SQLite or Turso Cloud).
type ReplicaRepository struct {
	db *sql.DB
}

func NewReplicaRepository(db *sql.DB) *ReplicaRepository {
	return &ReplicaRepository{db: db}
}

// GetSummary retrieves entity row counts and the latest scrobble timestamp in a single round-trip.
func (r *ReplicaRepository) GetSummary(ctx context.Context) (model.DBStatsSummary, error) {
	var sum model.DBStatsSummary
	var maxPlayed sql.NullInt64

	const query = `
		SELECT
			(SELECT COUNT(*) FROM artists),
			(SELECT COUNT(*) FROM tracks),
			(SELECT COUNT(*) FROM scrobble_logs),
			(SELECT COUNT(*) FROM artist_aliases),
			(SELECT COUNT(*) FROM track_aliases),
			(SELECT MAX(played_at) FROM scrobble_logs)
	`
	if err := r.db.QueryRowContext(ctx, query).Scan(
		&sum.ArtistsCount,
		&sum.TracksCount,
		&sum.LogsCount,
		&sum.ArtistAliasesCount,
		&sum.TrackAliasesCount,
		&maxPlayed,
	); err != nil {
		return sum, err
	}
	if maxPlayed.Valid && maxPlayed.Int64 > 0 {
		sum.LatestPlayed = time.Unix(maxPlayed.Int64, 0).Local()
	}

	return sum, nil
}

// GetMaxPlayedAt returns the latest scrobble UNIX timestamp in the database (0 if empty).
func (r *ReplicaRepository) GetMaxPlayedAt(ctx context.Context) (int64, error) {
	var maxPlayed sql.NullInt64
	if err := r.db.QueryRowContext(ctx, `SELECT MAX(played_at) FROM scrobble_logs`).Scan(&maxPlayed); err != nil {
		return 0, err
	}
	if !maxPlayed.Valid {
		return 0, nil
	}
	return maxPlayed.Int64, nil
}

func toNullString(s string) sql.NullString {
	if s == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
}

func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.Repeat("?,", n-1) + "?"
}

func toAnySlice(items []string) []any {
	res := make([]any, len(items))
	for i, v := range items {
		res[i] = v
	}
	return res
}
