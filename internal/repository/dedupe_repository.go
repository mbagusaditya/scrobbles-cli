package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
)

const dedupeDeleteChunkSize = 500 // Safely below SQLite's 999 bind-parameter limit

// DedupeRepository provides ordered scrobble log reads and batched duplicate deletion.
type DedupeRepository interface {
	StreamOrderedScrobbles(ctx context.Context, fn func(rec model.DedupeRecord) error) error
	DeleteByIDs(ctx context.Context, ids []string) (int, error)
}

var _ DedupeRepository = (*sqlDedupeRepository)(nil)

type sqlDedupeRepository struct {
	db *sql.DB
}

func NewDedupeRepository(db *sql.DB) DedupeRepository {
	return &sqlDedupeRepository{db: db}
}

// StreamOrderedScrobbles streams all scrobble_logs ordered chronologically without loading everything into raw SQL buffers at once.
func (r *sqlDedupeRepository) StreamOrderedScrobbles(ctx context.Context, fn func(rec model.DedupeRecord) error) error {
	const query = `
		SELECT
			sl.id,
			COALESCE(sl.track_id, ''),
			COALESCE(sl.raw_artist, a.name, ''),
			COALESCE(sl.raw_title, t.title, ''),
			COALESCE(sl.raw_album, ''),
			sl.played_at,
			sl.created_at
		FROM scrobble_logs sl
		LEFT JOIN tracks t ON t.id = sl.track_id
		LEFT JOIN artists a ON a.id = t.artist_id
		ORDER BY sl.played_at ASC, sl.created_at ASC, sl.id ASC
	`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return fmt.Errorf("failed to stream scrobble logs for deduplication: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var rec model.DedupeRecord
		if err := rows.Scan(
			&rec.ID,
			&rec.TrackID,
			&rec.RawArtist,
			&rec.RawTitle,
			&rec.RawAlbum,
			&rec.PlayedAt,
			&rec.CreatedAt,
		); err != nil {
			return fmt.Errorf("failed to scan scrobble log row: %w", err)
		}
		if err := fn(rec); err != nil {
			return err
		}
	}

	return rows.Err()
}

// DeleteByIDs removes duplicate scrobble_logs rows inside a single transaction using safe parameter chunks.
func (r *sqlDedupeRepository) DeleteByIDs(ctx context.Context, ids []string) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("failed to begin deduplication transaction: %w", err)
	}
	defer tx.Rollback()

	totalDeleted := 0

	for start := 0; start < len(ids); start += dedupeDeleteChunkSize {
		end := start + dedupeDeleteChunkSize
		if end > len(ids) {
			end = len(ids)
		}
		chunk := ids[start:end]

		placeholders := make([]string, len(chunk))
		args := make([]any, len(chunk))
		for i, id := range chunk {
			placeholders[i] = "?"
			args[i] = id
		}

		query := fmt.Sprintf("DELETE FROM scrobble_logs WHERE id IN (%s)", strings.Join(placeholders, ", "))
		res, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return totalDeleted, fmt.Errorf("failed to delete duplicate scrobble chunk: %w", err)
		}

		affected, err := res.RowsAffected()
		if err != nil {
			return totalDeleted, fmt.Errorf("failed to read deleted row count: %w", err)
		}
		totalDeleted += int(affected)
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("failed to commit deduplication transaction: %w", err)
	}

	return totalDeleted, nil
}
