package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/mbagusaditya/scrobbles-cli/internal/model"
)

// ResolverRepository menangani pemetaan scrobble_logs mentah ke tabel master artists dan tracks.
type ResolverRepository interface {
	CountUnlinked(ctx context.Context) (int, error)
	FetchUnlinkedBatch(ctx context.Context, limit int) ([]model.UnresolvedTrackItem, error)
	LinkUnresolvedBatch(ctx context.Context, items []model.UnresolvedTrackItem) (model.BatchLinkResult, error)
}

var _ ResolverRepository = (*sqlResolverRepository)(nil)

type sqlResolverRepository struct {
	db *sql.DB
}

func NewResolverRepository(db *sql.DB) ResolverRepository {
	return &sqlResolverRepository{db: db}
}

type trackLookupKey struct {
	artistID string
	title    string
	album    string
}

func (r *sqlResolverRepository) CountUnlinked(ctx context.Context) (int, error) {
	var count int
	err := r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM scrobble_logs WHERE track_id IS NULL").Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("gagal menghitung sisa scrobble unlinked: %w", err)
	}
	return count, nil
}

func (r *sqlResolverRepository) FetchUnlinkedBatch(ctx context.Context, limit int) ([]model.UnresolvedTrackItem, error) {
	const query = `
		SELECT DISTINCT raw_artist, raw_title, COALESCE(raw_album, '')
		FROM scrobble_logs
		WHERE track_id IS NULL
		  AND raw_artist IS NOT NULL
		  AND raw_title IS NOT NULL
		LIMIT ?
	`
	rows, err := r.db.QueryContext(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("gagal query unresolved scrobbles: %w", err)
	}
	defer rows.Close()

	var items []model.UnresolvedTrackItem
	for rows.Next() {
		var it model.UnresolvedTrackItem
		if err := rows.Scan(&it.RawArtist, &it.RawTitle, &it.RawAlbum); err != nil {
			return nil, fmt.Errorf("gagal scan baris unresolved: %w", err)
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

func (r *sqlResolverRepository) LinkUnresolvedBatch(ctx context.Context, items []model.UnresolvedTrackItem) (model.BatchLinkResult, error) {
	var res model.BatchLinkResult
	if len(items) == 0 {
		return res, nil
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return res, err
	}
	defer tx.Rollback()

	// 1. Preload hanya master artists & tracks yang relevan dengan batch ini (scoped preload, nol full scan).
	artistNames := uniqueArtistNames(items)
	artistMap, err := loadArtistMapByNamesTx(ctx, tx, artistNames)
	if err != nil {
		return res, err
	}

	existingArtistIDs := make([]string, 0, len(artistMap))
	for _, id := range artistMap {
		existingArtistIDs = append(existingArtistIDs, id)
	}
	trackMap, err := loadTrackMapByArtistIDsTx(ctx, tx, existingArtistIDs)
	if err != nil {
		return res, err
	}

	// 2. Siapkan prepared statement satu kali di luar loop.
	insertArtistStmt, err := tx.PrepareContext(ctx, `
		INSERT OR IGNORE INTO artists (id, name, created_at) VALUES (?, ?, ?)
	`)
	if err != nil {
		return res, err
	}
	defer insertArtistStmt.Close()

	insertTrackStmt, err := tx.PrepareContext(ctx, `
		INSERT OR IGNORE INTO tracks (id, artist_id, title, album_name, created_at) VALUES (?, ?, ?, ?, ?)
	`)
	if err != nil {
		return res, err
	}
	defer insertTrackStmt.Close()

	// raw_title dan raw_artist dikosongkan (NULL) karena WHERE memastikan nilainya identik dengan master.
	updateLogStmt, err := tx.PrepareContext(ctx, `
		UPDATE scrobble_logs
		SET track_id = ?,
		    raw_title = NULL,
		    raw_artist = NULL
		WHERE raw_artist = ? AND raw_title = ?
		  AND (raw_album = ? OR (raw_album IS NULL AND ? = ''))
		  AND track_id IS NULL
	`)
	if err != nil {
		return res, err
	}
	defer updateLogStmt.Close()

	now := time.Now().Unix()

	for _, it := range items {
		// 3. Pastikan artist ada
		artistID, exists := artistMap[it.RawArtist]
		if !exists {
			artistID = uuid.NewString()
			if _, err := insertArtistStmt.ExecContext(ctx, artistID, it.RawArtist, now); err != nil {
				return res, err
			}
			artistMap[it.RawArtist] = artistID
			res.NewArtists++
		}

		// 4. Pastikan track ada
		key := trackLookupKey{artistID: artistID, title: it.RawTitle, album: it.RawAlbum}
		trackID, exists := trackMap[key]
		if !exists {
			trackID = uuid.NewString()
			var albumVal sql.NullString
			if strings.TrimSpace(it.RawAlbum) != "" {
				albumVal = sql.NullString{String: it.RawAlbum, Valid: true}
			}
			if _, err := insertTrackStmt.ExecContext(ctx, trackID, artistID, it.RawTitle, albumVal, now); err != nil {
				return res, err
			}
			trackMap[key] = trackID
			res.NewTracks++
		}

		// 5. Tautkan track_id pada scrobble_logs (NULL-when-identical)
		upd, err := updateLogStmt.ExecContext(ctx, trackID, it.RawArtist, it.RawTitle, it.RawAlbum, it.RawAlbum)
		if err != nil {
			return res, fmt.Errorf("gagal update track_id di scrobble_logs: %w", err)
		}
		if affected, _ := upd.RowsAffected(); affected > 0 {
			res.UpdatedLogs += int(affected)
		}
	}

	if err := tx.Commit(); err != nil {
		return res, err
	}
	return res, nil
}

func uniqueArtistNames(items []model.UnresolvedTrackItem) []string {
	seen := make(map[string]struct{}, len(items))
	names := make([]string, 0, len(items))
	for _, it := range items {
		if _, ok := seen[it.RawArtist]; !ok {
			seen[it.RawArtist] = struct{}{}
			names = append(names, it.RawArtist)
		}
	}
	return names
}

func loadArtistMapByNamesTx(ctx context.Context, tx *sql.Tx, names []string) (map[string]string, error) {
	m := make(map[string]string, len(names))
	for i := 0; i < len(names); i += inClauseChunkSize {
		end := min(i+inClauseChunkSize, len(names))
		chunk := names[i:end]

		query := fmt.Sprintf(`SELECT id, name FROM artists WHERE name IN (%s)`, placeholders(len(chunk)))
		rows, err := tx.QueryContext(ctx, query, toAnySlice(chunk)...)
		if err != nil {
			return nil, err
		}

		for rows.Next() {
			var id, name string
			if err := rows.Scan(&id, &name); err != nil {
				_ = rows.Close()
				return nil, err
			}
			m[name] = id
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		_ = rows.Close()
	}
	return m, nil
}

func loadTrackMapByArtistIDsTx(ctx context.Context, tx *sql.Tx, artistIDs []string) (map[trackLookupKey]string, error) {
	m := make(map[trackLookupKey]string)
	for i := 0; i < len(artistIDs); i += inClauseChunkSize {
		end := min(i+inClauseChunkSize, len(artistIDs))
		chunk := artistIDs[i:end]

		query := fmt.Sprintf(`SELECT id, artist_id, title, COALESCE(album_name, '') FROM tracks WHERE artist_id IN (%s)`, placeholders(len(chunk)))
		rows, err := tx.QueryContext(ctx, query, toAnySlice(chunk)...)
		if err != nil {
			return nil, err
		}

		for rows.Next() {
			var id string
			var k trackLookupKey
			if err := rows.Scan(&id, &k.artistID, &k.title, &k.album); err != nil {
				_ = rows.Close()
				return nil, err
			}
			m[k] = id
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		_ = rows.Close()
	}
	return m, nil
}
