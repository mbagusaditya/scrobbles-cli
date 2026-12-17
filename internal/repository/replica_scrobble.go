package repository

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
)

// ListScrobbleFingerprints scans lightweight composite keys using the covering unique index.
func (r *ReplicaRepository) ListScrobbleFingerprints(ctx context.Context) ([]model.ScrobbleFingerprint, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT played_at, raw_artist, raw_title
		FROM scrobble_logs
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

// ListScrobbleLogsByFingerprints fetches full scrobble_logs rows matching the given fingerprints
// in safe bind-parameter chunks (250 tuples per query), matching idx_scrobble_logs_unique_event column order.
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
			SELECT id, track_id, raw_title, raw_artist, raw_album, played_at, created_at
			FROM scrobble_logs
			WHERE (raw_artist, raw_title, played_at) IN (%s)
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
			var trackID, rawAlbum sql.NullString
			if err := rows.Scan(&l.ID, &trackID, &l.RawTitle, &l.RawArtist, &rawAlbum, &l.PlayedAt, &l.CreatedAt); err != nil {
				_ = rows.Close()
				return nil, err
			}
			l.TrackID = trackID.String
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
		var trackID, rawAlbum sql.NullString
		if err := rows.Scan(&l.ID, &trackID, &l.RawTitle, &l.RawArtist, &rawAlbum, &l.PlayedAt, &l.CreatedAt); err != nil {
			return nil, err
		}
		l.TrackID = trackID.String
		l.RawAlbum = rawAlbum.String
		logs = append(logs, l)
	}
	return logs, rows.Err()
}

// UpsertScrobbleLogsBatch inserts new scrobbles idempotently and links track_id only when previously NULL.
func (r *ReplicaRepository) UpsertScrobbleLogsBatch(ctx context.Context, batch []model.ReplicaScrobbleLog) (int, error) {
	if len(batch) == 0 {
		return 0, nil
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO scrobble_logs (id, track_id, raw_title, raw_artist, raw_album, played_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(raw_artist, raw_title, played_at) DO UPDATE SET
			track_id = excluded.track_id
		WHERE scrobble_logs.track_id IS NULL AND excluded.track_id IS NOT NULL
	`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()

	affected := 0
	for _, l := range batch {
		res, err := stmt.ExecContext(
			ctx,
			l.ID,
			toNullString(l.TrackID),
			l.RawTitle,
			l.RawArtist,
			toNullString(l.RawAlbum),
			l.PlayedAt,
			l.CreatedAt,
		)
		if err != nil {
			return 0, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			affected++
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return affected, nil
}
