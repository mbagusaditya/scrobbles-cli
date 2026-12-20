package repository

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net"
	"strings"
	"syscall"
	"time"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
)

const (
	inClauseChunkSize    = 200
	fingerprintChunkSize = 250 // 250 tuples * 3 bind params = 750 params (safe under SQLite's 999 limit)

	replicaMaxRetries = 3
	replicaBaseDelay  = 500 * time.Millisecond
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

func isTransientNetworkErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, syscall.ECONNRESET) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}

	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "eof") ||
		strings.Contains(msg, "connection reset") ||
		strings.Contains(msg, "broken pipe") ||
		strings.Contains(msg, "tls handshake timeout")
}

func withReplicaRetry(ctx context.Context, maxRetries int, baseDelay time.Duration, fn func() error) error {
	var err error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		err = fn()
		if err == nil || !isTransientNetworkErr(err) || attempt == maxRetries {
			return err
		}

		delay := baseDelay * time.Duration(1<<attempt) // 500ms, 1s, 2s
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
	return err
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
