package service

import (
	"strings"
	"testing"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
)

func TestMergeAndRankTracksWithArtistFilter(t *testing.T) {
	svc := NewTopService(nil, nil)

	raw := []model.TopItem{
		{Name: "Track A", Detail: "Artist One", Count: 5},
		{Name: "track a", Detail: "artist one", Count: 3},
		{Name: "Track B", Detail: "Artist One", Count: 4},
		{Name: "Track C", Detail: "Artist Two", Count: 20},
	}

	got := svc.mergeAndRankTracks(raw, 10, false, "  artist one ")
	if len(got) != 2 {
		t.Fatalf("got %d tracks, want 2: %+v", len(got), got)
	}
	if !strings.EqualFold(got[0].Name, "Track A") || got[0].Count != 8 {
		t.Fatalf("rank 1 = %+v, want Track A (8)", got[0])
	}
	if !strings.EqualFold(got[1].Name, "Track B") || got[1].Count != 4 {
		t.Fatalf("rank 2 = %+v, want Track B (4)", got[1])
	}
}
