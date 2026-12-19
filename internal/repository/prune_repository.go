package repository

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
)

// PruneRepository handles detection and cleanup of unreferenced master records.
type PruneRepository interface {
	FindOrphanTracks(ctx context.Context) ([]model.OrphanTrack, error)
	FindOrphanArtists(ctx context.Context, includeCascade bool) ([]model.OrphanArtist, error)
	DeleteOrphans(ctx context.Context, tracksOnly, artistsOnly bool) (deletedTracks int64, deletedArtists int64, err error)
}

var _ PruneRepository = (*sqlPruneRepository)(nil)

type sqlPruneRepository struct {
	db *sql.DB
}

func NewPruneRepository(db *sql.DB) PruneRepository {
	return &sqlPruneRepository{db: db}
}

func (r *sqlPruneRepository) FindOrphanTracks(ctx context.Context) ([]model.OrphanTrack, error) {
	const query = `
		SELECT t.id, a.name, t.title
		FROM tracks t
		JOIN artists a ON a.id = t.artist_id
		WHERE NOT EXISTS (
			SELECT 1 FROM scrobble_logs sl WHERE sl.track_id = t.id
		)
		ORDER BY a.name ASC, t.title ASC
	`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query orphan tracks: %w", err)
	}
	defer rows.Close()

	var tracks []model.OrphanTrack
	for rows.Next() {
		var t model.OrphanTrack
		if err := rows.Scan(&t.ID, &t.ArtistName, &t.Title); err != nil {
			return nil, fmt.Errorf("failed to scan orphan track row: %w", err)
		}
		tracks = append(tracks, t)
	}
	return tracks, rows.Err()
}

func (r *sqlPruneRepository) FindOrphanArtists(ctx context.Context, includeCascade bool) ([]model.OrphanArtist, error) {
	var query string
	if includeCascade {
		// Include artists whose only tracks are 0-play orphans that will be removed in the same run.
		query = `
			SELECT a.id, a.name
			FROM artists a
			WHERE NOT EXISTS (
				SELECT 1 FROM tracks t
				WHERE t.artist_id = a.id
				  AND EXISTS (SELECT 1 FROM scrobble_logs sl WHERE sl.track_id = t.id)
			)
			ORDER BY a.name ASC
		`
	} else {
		// Strict mode for --artists-only: only artists with zero rows in tracks.
		query = `
			SELECT a.id, a.name
			FROM artists a
			WHERE NOT EXISTS (
				SELECT 1 FROM tracks t WHERE t.artist_id = a.id
			)
			ORDER BY a.name ASC
		`
	}

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query orphan artists: %w", err)
	}
	defer rows.Close()

	var artists []model.OrphanArtist
	for rows.Next() {
		var a model.OrphanArtist
		if err := rows.Scan(&a.ID, &a.Name); err != nil {
			return nil, fmt.Errorf("failed to scan orphan artist row: %w", err)
		}
		artists = append(artists, a)
	}
	return artists, rows.Err()
}

func (r *sqlPruneRepository) DeleteOrphans(ctx context.Context, tracksOnly, artistsOnly bool) (deletedTracks int64, deletedArtists int64, err error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to start prune transaction: %w", err)
	}
	defer tx.Rollback()

	// Always delete tracks before artists so cascaded orphan artists are removed in one pass.
	if !artistsOnly {
		res, execErr := tx.ExecContext(ctx, `
			DELETE FROM tracks
			WHERE NOT EXISTS (
				SELECT 1 FROM scrobble_logs sl WHERE sl.track_id = tracks.id
			)
		`)
		if execErr != nil {
			return 0, 0, fmt.Errorf("failed to delete orphan tracks: %w", execErr)
		}
		deletedTracks, err = res.RowsAffected()
		if err != nil {
			return 0, 0, fmt.Errorf("failed to read deleted tracks count: %w", err)
		}
	}

	if !tracksOnly {
		res, execErr := tx.ExecContext(ctx, `
			DELETE FROM artists
			WHERE NOT EXISTS (
				SELECT 1 FROM tracks t WHERE t.artist_id = artists.id
			)
		`)
		if execErr != nil {
			return 0, 0, fmt.Errorf("failed to delete orphan artists: %w", execErr)
		}
		deletedArtists, err = res.RowsAffected()
		if err != nil {
			return 0, 0, fmt.Errorf("failed to read deleted artists count: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, 0, fmt.Errorf("failed to commit prune transaction: %w", err)
	}
	return deletedTracks, deletedArtists, nil
}
