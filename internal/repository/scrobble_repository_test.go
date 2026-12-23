package repository

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	_ "modernc.org/sqlite"
)

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open in-memory sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	const schema = `
		CREATE TABLE artists (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL
		);
		CREATE TABLE tracks (
			id TEXT PRIMARY KEY,
			artist_id TEXT NOT NULL,
			title TEXT NOT NULL
		);
		CREATE TABLE scrobble_logs (
			id TEXT PRIMARY KEY,
			track_id TEXT,
			raw_title TEXT,
			raw_artist TEXT,
			raw_album TEXT,
			played_at INTEGER NOT NULL,
			created_at INTEGER NOT NULL
		);
		CREATE TABLE artist_aliases (
			id TEXT PRIMARY KEY,
			alias_name TEXT NOT NULL UNIQUE,
			canonical_name TEXT NOT NULL,
			source TEXT NOT NULL,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		);
		CREATE TABLE track_aliases (
			id TEXT PRIMARY KEY,
			artist_name TEXT NOT NULL,
			alias_title TEXT NOT NULL,
			canonical_title TEXT NOT NULL,
			source TEXT NOT NULL,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL,
			UNIQUE(artist_name, alias_title)
		);
	`
	if _, err := db.Exec(schema); err != nil {
		t.Fatalf("init test schema: %v", err)
	}
	return db
}

func TestScrobbleRepository_GetLastPlayedAt(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	repo := NewScrobbleRepository(db)

	last, err := repo.GetLastPlayedAt(ctx)
	if err != nil {
		t.Fatalf("unexpected error on empty db: %v", err)
	}
	if !last.IsZero() {
		t.Errorf("expected zero time on empty db, got %v", last)
	}

	t1 := time.Date(2026, time.December, 20, 10, 0, 0, 0, time.UTC)
	t2 := t1.Add(2 * time.Hour)
	_, _, err = repo.InsertBatch(ctx, []*model.Scrobble{
		{ID: "s1", RawTitle: "迷星叫", RawArtist: "MyGO!!!!!", PlayedAt: t1, CreatedAt: t1},
		{ID: "s2", RawTitle: "潜在表明", RawArtist: "MyGO!!!!!", PlayedAt: t2, CreatedAt: t2},
	})
	if err != nil {
		t.Fatalf("InsertBatch failed: %v", err)
	}

	last, err = repo.GetLastPlayedAt(ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !last.Equal(t2) {
		t.Errorf("GetLastPlayedAt = %v, want %v", last, t2)
	}
}

func TestScrobbleRepository_InsertBatch_AliasDedupe(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	repo := NewScrobbleRepository(db)

	// Seed alias: Pastel＊Palettes (fullwidth) -> Pastel*Palettes
	if _, err := db.Exec(`
		INSERT INTO artist_aliases (id, alias_name, canonical_name, source, created_at, updated_at)
		VALUES ('a1', 'Pastel＊Palettes', 'Pastel*Palettes', 'manual', 100, 100);
	`); err != nil {
		t.Fatalf("seed artist alias: %v", err)
	}

	// Seed linked artist/track row using canonical artist name (simulates schema v4 NULL-when-identical)
	if _, err := db.Exec(`
		INSERT INTO artists (id, name) VALUES ('art1', 'Pastel*Palettes');
		INSERT INTO tracks (id, artist_id, title) VALUES ('trk1', 'art1', 'Shuwarin☆Dreaming');
		INSERT INTO scrobble_logs (id, track_id, raw_title, raw_artist, raw_album, played_at, created_at)
		VALUES ('orig1', 'trk1', NULL, NULL, 'Single', 1700000000, 1700000000);
	`); err != nil {
		t.Fatalf("seed canonical scrobble: %v", err)
	}

	ts := time.Unix(1700000000, 0).UTC()
	// Di TestScrobbleRepository_InsertBatch_AliasDedupe:
	inserted, skipped, err := repo.InsertBatch(ctx, []*model.Scrobble{
		{
			ID:        "dup1",
			RawArtist: "Pastel＊Palettes",
			RawTitle:  "Shuwarin☆Dreaming",
			RawAlbum:  sql.NullString{String: "Single", Valid: true},
			PlayedAt:  ts,
			CreatedAt: ts,
		},
		{
			ID:        "new1",
			RawArtist: "MyGO!!!!!",
			RawTitle:  "迷星叫",
			RawAlbum:  sql.NullString{String: "迷跡波", Valid: true},
			PlayedAt:  ts.Add(time.Minute),
			CreatedAt: ts.Add(time.Minute),
		},
	})
	if err != nil {
		t.Fatalf("InsertBatch failed: %v", err)
	}
	if inserted != 1 || skipped != 1 {
		t.Errorf("inserted=%d skipped=%d, want inserted=1 skipped=1", inserted, skipped)
	}
}

func TestScrobbleRepository_List_FiltersAndOrder(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	repo := NewScrobbleRepository(db)

	base := time.Date(2026, time.December, 1, 10, 0, 0, 0, time.UTC)
	_, _, err := repo.InsertBatch(ctx, []*model.Scrobble{
		{ID: "1", RawArtist: "MyGO!!!!!", RawTitle: "迷星叫", RawAlbum: sql.NullString{String: "迷跡波", Valid: true}, PlayedAt: base, CreatedAt: base},
		{ID: "2", RawArtist: "Ave Mujica", RawTitle: "KiLLKiSS", RawAlbum: sql.NullString{String: "Alea", Valid: true}, PlayedAt: base.Add(time.Hour), CreatedAt: base.Add(time.Hour)},
		{ID: "3", RawArtist: "MyGO!!!!!", RawTitle: "潜在表明", RawAlbum: sql.NullString{String: "迷跡波", Valid: true}, PlayedAt: base.Add(2 * time.Hour), CreatedAt: base.Add(2 * time.Hour)},
	})
	if err != nil {
		t.Fatalf("InsertBatch failed: %v", err)
	}

	rows, err := repo.List(ctx, model.ScrobbleListFilter{
		Artist: "mygo!!!!!",
		Limit:  10,
	})
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(rows) != 2 || rows[0].ID != "3" || rows[1].ID != "1" {
		t.Errorf("unexpected filtered DESC rows: %+v", rows)
	}

	ascRows, err := repo.List(ctx, model.ScrobbleListFilter{
		Artist:  "MyGO!!!!!",
		Reverse: true,
		Limit:   10,
	})
	if err != nil {
		t.Fatalf("List reverse failed: %v", err)
	}
	if len(ascRows) != 2 || ascRows[0].ID != "1" || ascRows[1].ID != "3" {
		t.Errorf("unexpected ASC rows: %+v", ascRows)
	}
}
