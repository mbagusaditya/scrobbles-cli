package repository

import (
	"context"
	"database/sql"
	"fmt"
	"os"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
)

// ResetRepository handles row counting, backup, wipe, and compaction for a database target.
type ResetRepository interface {
	InspectCounts(ctx context.Context) (model.ResetCounts, error)
	Backup(ctx context.Context, destPath string) error
	Wipe(ctx context.Context, withAliases bool) (model.ResetCounts, error)
	Vacuum(ctx context.Context) error
}

var _ ResetRepository = (*sqlResetRepository)(nil)

type sqlResetRepository struct {
	db *sql.DB
}

func NewResetRepository(db *sql.DB) ResetRepository {
	return &sqlResetRepository{db: db}
}

func (r *sqlResetRepository) InspectCounts(ctx context.Context) (model.ResetCounts, error) {
	var counts model.ResetCounts

	queries := []struct {
		query string
		dest  *int64
		name  string
	}{
		{`SELECT COUNT(*) FROM scrobble_logs`, &counts.ScrobbleLogs, "scrobble_logs"},
		{`SELECT COUNT(*) FROM tracks`, &counts.Tracks, "tracks"},
		{`SELECT COUNT(*) FROM artists`, &counts.Artists, "artists"},
		{`SELECT COUNT(*) FROM track_aliases`, &counts.TrackAliases, "track_aliases"},
		{`SELECT COUNT(*) FROM artist_aliases`, &counts.ArtistAliases, "artist_aliases"},
	}

	for _, q := range queries {
		if err := r.db.QueryRowContext(ctx, q.query).Scan(q.dest); err != nil {
			return model.ResetCounts{}, fmt.Errorf("failed to count rows in %s: %w", q.name, err)
		}
	}

	return counts, nil
}

// Backup writes a consistent SQLite snapshot using VACUUM INTO (safe with WAL mode).
func (r *sqlResetRepository) Backup(ctx context.Context, destPath string) error {
	if err := os.Remove(destPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to replace existing backup file (%s): %w", destPath, err)
	}
	if _, err := r.db.ExecContext(ctx, `VACUUM INTO ?`, destPath); err != nil {
		return fmt.Errorf("failed to create pre-reset backup (%s): %w", destPath, err)
	}
	return nil
}

func (r *sqlResetRepository) Wipe(ctx context.Context, withAliases bool) (model.ResetCounts, error) {
	var deleted model.ResetCounts

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return deleted, fmt.Errorf("failed to start reset transaction: %w", err)
	}
	defer tx.Rollback()

	// Delete in FK-safe order: scrobble_logs -> tracks -> artists.
	res, err := tx.ExecContext(ctx, `DELETE FROM scrobble_logs`)
	if err != nil {
		return deleted, fmt.Errorf("failed to clear scrobble_logs: %w", err)
	}
	if deleted.ScrobbleLogs, err = res.RowsAffected(); err != nil {
		return deleted, fmt.Errorf("failed to read deleted scrobble_logs count: %w", err)
	}

	res, err = tx.ExecContext(ctx, `DELETE FROM tracks`)
	if err != nil {
		return deleted, fmt.Errorf("failed to clear tracks: %w", err)
	}
	if deleted.Tracks, err = res.RowsAffected(); err != nil {
		return deleted, fmt.Errorf("failed to read deleted tracks count: %w", err)
	}

	res, err = tx.ExecContext(ctx, `DELETE FROM artists`)
	if err != nil {
		return deleted, fmt.Errorf("failed to clear artists: %w", err)
	}
	if deleted.Artists, err = res.RowsAffected(); err != nil {
		return deleted, fmt.Errorf("failed to read deleted artists count: %w", err)
	}

	if withAliases {
		res, err = tx.ExecContext(ctx, `DELETE FROM track_aliases`)
		if err != nil {
			return deleted, fmt.Errorf("failed to clear track_aliases: %w", err)
		}
		if deleted.TrackAliases, err = res.RowsAffected(); err != nil {
			return deleted, fmt.Errorf("failed to read deleted track_aliases count: %w", err)
		}

		res, err = tx.ExecContext(ctx, `DELETE FROM artist_aliases`)
		if err != nil {
			return deleted, fmt.Errorf("failed to clear artist_aliases: %w", err)
		}
		if deleted.ArtistAliases, err = res.RowsAffected(); err != nil {
			return deleted, fmt.Errorf("failed to read deleted artist_aliases count: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return deleted, fmt.Errorf("failed to commit reset transaction: %w", err)
	}

	return deleted, nil
}

func (r *sqlResetRepository) Vacuum(ctx context.Context) error {
	if _, err := r.db.ExecContext(ctx, `VACUUM`); err != nil {
		return fmt.Errorf("failed to vacuum database after reset: %w", err)
	}
	return nil
}
