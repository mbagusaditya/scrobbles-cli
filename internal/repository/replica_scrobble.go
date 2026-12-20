package repository

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
)

// ListScrobbleFingerprints scans composite keys resolved via LEFT JOIN so
// NULL-when-identical rows still produce complete fingerprints for diffing.
func (r *ReplicaRepository) ListScrobbleFingerprints(ctx context.Context) ([]model.ScrobbleFingerprint, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT
			sl.played_at,
			COALESCE(sl.raw_artist, a.name, ''),
			COALESCE(sl.raw_title, t.title, '')
		FROM scrobble_logs sl
		LEFT JOIN tracks t ON t.id = sl.track_id
		LEFT JOIN artists a ON a.id = t.artist_id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var fps []model.ScrobbleFingerprint
	for rows.Next() {
		var fp model.ScrobbleFingerprint
		if err := rows.Scan(&fp.PlayedAt, &fp.RawArtist, &fp.RawTitle); err != nil {
			return nil, err
		}
		fps = append(fps, fp)
	}
	return fps, rows.Err()
}

// ListScrobbleLogsByFingerprints fetches scrobble_logs rows matching the given resolved fingerprints
// in safe bind-parameter chunks (250 tuples per query). NULL raw_title/raw_artist are preserved as empty strings.
func (r *ReplicaRepository) ListScrobbleLogsByFingerprints(ctx context.Context, fps []model.ScrobbleFingerprint) ([]model.ReplicaScrobbleLog, error) {
	if len(fps) == 0 {
		return nil, nil
	}

	var logs []model.ReplicaScrobbleLog
	for i := 0; i < len(fps); i += fingerprintChunkSize {
		end := min(i+fingerprintChunkSize, len(fps))
		chunk := fps[i:end]

		tuplePlaceholders := strings.Repeat("(?,?,?),", len(chunk)-1) + "(?,?,?)"
		query := fmt.Sprintf(`
			SELECT sl.id, sl.track_id, sl.raw_title, sl.raw_artist, sl.raw_album, sl.played_at, sl.created_at
			FROM scrobble_logs sl
			LEFT JOIN tracks t ON t.id = sl.track_id
			LEFT JOIN artists a ON a.id = t.artist_id
			WHERE (COALESCE(sl.raw_artist, a.name, ''), COALESCE(sl.raw_title, t.title, ''), sl.played_at) IN (%s)
		`, tuplePlaceholders)

		args := make([]any, 0, len(chunk)*3)
		for _, fp := range chunk {
			args = append(args, fp.RawArtist, fp.RawTitle, fp.PlayedAt)
		}

		rows, err := r.db.QueryContext(ctx, query, args...)
		if err != nil {
			return nil, err
		}

		for rows.Next() {
			var l model.ReplicaScrobbleLog
			var trackID, rawTitle, rawArtist, rawAlbum sql.NullString
			if err := rows.Scan(&l.ID, &trackID, &rawTitle, &rawArtist, &rawAlbum, &l.PlayedAt, &l.CreatedAt); err != nil {
				_ = rows.Close()
				return nil, err
			}
			l.TrackID = trackID.String
			l.RawTitle = rawTitle.String
			l.RawArtist = rawArtist.String
			l.RawAlbum = rawAlbum.String
			logs = append(logs, l)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		_ = rows.Close()
	}

	sort.Slice(logs, func(i, j int) bool {
		return logs[i].PlayedAt < logs[j].PlayedAt
	})

	return logs, nil
}

// ListScrobbleLogsSince fetches scrobble_logs starting from minPlayedAt (or all logs if minPlayedAt <= 0).
// NULL raw_title/raw_artist are preserved as empty strings for lossless replication.
func (r *ReplicaRepository) ListScrobbleLogsSince(ctx context.Context, minPlayedAt int64) ([]model.ReplicaScrobbleLog, error) {
	var rows *sql.Rows
	var err error

	if minPlayedAt > 0 {
		rows, err = r.db.QueryContext(ctx, `
			SELECT id, track_id, raw_title, raw_artist, raw_album, played_at, created_at
			FROM scrobble_logs
			WHERE played_at >= ?
			ORDER BY played_at ASC
		`, minPlayedAt)
	} else {
		rows, err = r.db.QueryContext(ctx, `
			SELECT id, track_id, raw_title, raw_artist, raw_album, played_at, created_at
			FROM scrobble_logs
			ORDER BY played_at ASC
		`)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var logs []model.ReplicaScrobbleLog
	for rows.Next() {
		var l model.ReplicaScrobbleLog
		var trackID, rawTitle, rawArtist, rawAlbum sql.NullString
		if err := rows.Scan(&l.ID, &trackID, &rawTitle, &rawArtist, &rawAlbum, &l.PlayedAt, &l.CreatedAt); err != nil {
			return nil, err
		}
		l.TrackID = trackID.String
		l.RawTitle = rawTitle.String
		l.RawArtist = rawArtist.String
		l.RawAlbum = rawAlbum.String
		logs = append(logs, l)
	}
	return logs, rows.Err()
}

// UpsertScrobbleLogsBatch inserts new scrobbles idempotently across PK (id) and both v4 partial unique indexes.
// Empty RawTitle / RawArtist are persisted as SQL NULL to preserve NULL-when-identical storage across replicas.
// Transient network errors (such as EOF or connection reset) are retried automatically.
func (r *ReplicaRepository) UpsertScrobbleLogsBatch(ctx context.Context, batch []model.ReplicaScrobbleLog) (int, error) {
	if len(batch) == 0 {
		return 0, nil
	}

	var affected int
	err := withReplicaRetry(ctx, replicaMaxRetries, replicaBaseDelay, func() error {
		tx, err := r.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()

		stmt, err := tx.PrepareContext(ctx, `
			INSERT OR IGNORE INTO scrobble_logs (id, track_id, raw_title, raw_artist, raw_album, played_at, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)
		`)
		if err != nil {
			return err
		}
		defer stmt.Close()

		batchAffected := 0
		for _, l := range batch {
			res, err := stmt.ExecContext(
				ctx,
				l.ID,
				toNullString(l.TrackID),
				toNullString(l.RawTitle),
				toNullString(l.RawArtist),
				toNullString(l.RawAlbum),
				l.PlayedAt,
				l.CreatedAt,
			)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n > 0 {
				batchAffected++
			}
		}

		if err := tx.Commit(); err != nil {
			return err
		}
		affected = batchAffected
		return nil
	})
	if err != nil {
		return 0, err
	}
	return affected, nil
}
