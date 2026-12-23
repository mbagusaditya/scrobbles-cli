package repository

import (
	"context"
	"testing"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
)

func TestReplicaRepository_ArtistAliases_LastWriteWins(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	repo := NewReplicaRepository(db)

	// Initial insert
	affected, err := repo.UpsertArtistAliasesBatch(ctx, []model.ArtistAlias{
		{ID: "a1", From: "mygo", To: "MyGO", Source: "manual", CreatedAt: 100, UpdatedAt: 100},
	})
	if err != nil {
		t.Fatalf("initial upsert failed: %v", err)
	}
	if affected != 1 {
		t.Errorf("affected = %d, want 1", affected)
	}

	// Older update should be ignored
	affected, err = repo.UpsertArtistAliasesBatch(ctx, []model.ArtistAlias{
		{ID: "a2", From: "mygo", To: "Old Name", Source: "manual", CreatedAt: 50, UpdatedAt: 50},
	})
	if err != nil {
		t.Fatalf("older upsert failed: %v", err)
	}
	if affected != 0 {
		t.Errorf("expected older update to be ignored (affected=0), got %d", affected)
	}

	// Newer update should overwrite
	affected, err = repo.UpsertArtistAliasesBatch(ctx, []model.ArtistAlias{
		{ID: "a3", From: "mygo", To: "MyGO!!!!!", Source: "manual", CreatedAt: 200, UpdatedAt: 200},
	})
	if err != nil {
		t.Fatalf("newer upsert failed: %v", err)
	}
	if affected != 1 {
		t.Errorf("expected newer update to apply (affected=1), got %d", affected)
	}

	all, err := repo.ListAllArtistAliases(ctx)
	if err != nil {
		t.Fatalf("ListAllArtistAliases failed: %v", err)
	}
	if len(all) != 1 || all[0].To != "MyGO!!!!!" || all[0].UpdatedAt != 200 {
		t.Errorf("unexpected artist aliases: %+v", all)
	}
}

func TestReplicaRepository_TrackAliases_LastWriteWins(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	repo := NewReplicaRepository(db)

	affected, err := repo.UpsertTrackAliasesBatch(ctx, []model.TrackAlias{
		{ID: "t1", Artist: "MyGO!!!!!", From: "Mayoiuta", To: "Mayoiuta (TV)", Source: "manual", CreatedAt: 100, UpdatedAt: 100},
	})
	if err != nil {
		t.Fatalf("initial upsert failed: %v", err)
	}
	if affected != 1 {
		t.Errorf("affected = %d, want 1", affected)
	}

	// Same timestamp with different canonical title should update
	affected, err = repo.UpsertTrackAliasesBatch(ctx, []model.TrackAlias{
		{ID: "t2", Artist: "MyGO!!!!!", From: "Mayoiuta", To: "迷星叫", Source: "manual", CreatedAt: 100, UpdatedAt: 100},
	})
	if err != nil {
		t.Fatalf("same-ts upsert failed: %v", err)
	}
	if affected != 1 {
		t.Errorf("expected same-ts canonical change to apply (affected=1), got %d", affected)
	}

	all, err := repo.ListAllTrackAliases(ctx)
	if err != nil {
		t.Fatalf("ListAllTrackAliases failed: %v", err)
	}
	if len(all) != 1 || all[0].To != "迷星叫" {
		t.Errorf("unexpected track aliases: %+v", all)
	}
}
