package repository

import (
	"context"
	"fmt"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
)

// ListAllArtistAliases retrieves all artist alias rows for natural-key replication diffing.
func (r *ReplicaRepository) ListAllArtistAliases(ctx context.Context) ([]model.ArtistAlias, error) {
	const query = `
		SELECT id, alias_name, canonical_name, source, created_at, updated_at
		FROM artist_aliases
		ORDER BY alias_name COLLATE NOCASE ASC;
	`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list replica artist aliases: %w", err)
	}
	defer rows.Close()

	var result []model.ArtistAlias
	for rows.Next() {
		var item model.ArtistAlias
		var source string
		if err := rows.Scan(
			&item.ID,
			&item.From,
			&item.To,
			&source,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan replica artist alias: %w", err)
		}
		item.Source = model.AliasSource(source)
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate replica artist aliases: %w", err)
	}

	return result, nil
}

// ListAllTrackAliases retrieves all track alias rows for natural-key replication diffing.
func (r *ReplicaRepository) ListAllTrackAliases(ctx context.Context) ([]model.TrackAlias, error) {
	const query = `
		SELECT id, artist_name, alias_title, canonical_title, source, created_at, updated_at
		FROM track_aliases
		ORDER BY artist_name COLLATE NOCASE ASC, alias_title COLLATE NOCASE ASC;
	`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list replica track aliases: %w", err)
	}
	defer rows.Close()

	var result []model.TrackAlias
	for rows.Next() {
		var item model.TrackAlias
		var source string
		if err := rows.Scan(
			&item.ID,
			&item.Artist,
			&item.From,
			&item.To,
			&source,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan replica track alias: %w", err)
		}
		item.Source = model.AliasSource(source)
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate replica track aliases: %w", err)
	}

	return result, nil
}

// UpsertArtistAliasesBatch inserts or updates artist aliases using natural-key last-write-wins semantics.
func (r *ReplicaRepository) UpsertArtistAliasesBatch(ctx context.Context, aliases []model.ArtistAlias) (int, error) {
	if len(aliases) == 0 {
		return 0, nil
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin replica artist aliases transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	const query = `
		INSERT INTO artist_aliases (id, alias_name, canonical_name, source, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(alias_name) DO UPDATE SET
			canonical_name = excluded.canonical_name,
			source = excluded.source,
			updated_at = excluded.updated_at
		WHERE excluded.updated_at > artist_aliases.updated_at
		   OR (excluded.updated_at = artist_aliases.updated_at AND artist_aliases.canonical_name != excluded.canonical_name);
	`

	stmt, err := tx.PrepareContext(ctx, query)
	if err != nil {
		return 0, fmt.Errorf("prepare replica artist aliases upsert: %w", err)
	}
	defer stmt.Close()

	affectedTotal := 0
	for _, a := range aliases {
		id := a.ID
		if id == "" {
			id, err = generateAliasID()
			if err != nil {
				return 0, fmt.Errorf("generate replica artist alias id: %w", err)
			}
		}

		res, err := stmt.ExecContext(ctx, id, a.From, a.To, string(normalizeAliasSource(a.Source)), a.CreatedAt, a.UpdatedAt)
		if err != nil {
			return 0, fmt.Errorf("upsert replica artist alias %q -> %q: %w", a.From, a.To, err)
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("check replica artist alias rows affected: %w", err)
		}
		affectedTotal += int(affected)
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit replica artist aliases transaction: %w", err)
	}
	return affectedTotal, nil
}

// UpsertTrackAliasesBatch inserts or updates track aliases using natural-key last-write-wins semantics.
func (r *ReplicaRepository) UpsertTrackAliasesBatch(ctx context.Context, aliases []model.TrackAlias) (int, error) {
	if len(aliases) == 0 {
		return 0, nil
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin replica track aliases transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	const query = `
		INSERT INTO track_aliases (id, artist_name, alias_title, canonical_title, source, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(artist_name, alias_title) DO UPDATE SET
			canonical_title = excluded.canonical_title,
			source = excluded.source,
			updated_at = excluded.updated_at
		WHERE excluded.updated_at > track_aliases.updated_at
		   OR (excluded.updated_at = track_aliases.updated_at AND track_aliases.canonical_title != excluded.canonical_title);
	`

	stmt, err := tx.PrepareContext(ctx, query)
	if err != nil {
		return 0, fmt.Errorf("prepare replica track aliases upsert: %w", err)
	}
	defer stmt.Close()

	affectedTotal := 0
	for _, t := range aliases {
		id := t.ID
		if id == "" {
			id, err = generateAliasID()
			if err != nil {
				return 0, fmt.Errorf("generate replica track alias id: %w", err)
			}
		}

		res, err := stmt.ExecContext(ctx, id, t.Artist, t.From, t.To, string(normalizeAliasSource(t.Source)), t.CreatedAt, t.UpdatedAt)
		if err != nil {
			return 0, fmt.Errorf("upsert replica track alias %q (%q -> %q): %w", t.Artist, t.From, t.To, err)
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("check replica track alias rows affected: %w", err)
		}
		affectedTotal += int(affected)
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit replica track aliases transaction: %w", err)
	}
	return affectedTotal, nil
}
