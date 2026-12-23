package service

import (
	"testing"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
)

func TestArtistAliasIndex_Resolve(t *testing.T) {
	idx := newArtistAliasIndex([]model.ArtistAlias{
		{From: "Pastel＊Palettes", To: "Pastel*Palettes"},
		{From: "mygo", To: "MyGO!!!!!"},
		// Multi-hop chain: a -> b -> c -> d
		{From: "a", To: "b"},
		{From: "b", To: "c"},
		{From: "c", To: "d"},
		// Exceeds maxAliasResolutionHops (5): h0 -> h1 -> h2 -> h3 -> h4 -> h5 -> h6
		{From: "h0", To: "h1"},
		{From: "h1", To: "h2"},
		{From: "h2", To: "h3"},
		{From: "h3", To: "h4"},
		{From: "h4", To: "h5"},
		{From: "h5", To: "h6"},
		// Self-loop (case-insensitive)
		{From: "Ave Mujica", To: "ave mujica"},
	})

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"fullwidth asterisk normalization", "Pastel＊Palettes", "Pastel*Palettes"},
		{"case-insensitive lookup", "  MYGO  ", "MyGO!!!!!"},
		{"unknown artist trimmed", "  kessoku band  ", "kessoku band"},
		{"multi-hop chain within limit", "a", "d"},
		{"stops at maxAliasResolutionHops", "h0", "h5"},
		{"self-loop stops immediately", "Ave Mujica", "Ave Mujica"},
		{"empty input", "   ", ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := idx.resolve(tc.input); got != tc.want {
				t.Errorf("resolve(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestTrackAliasIndex_Resolve(t *testing.T) {
	artistIdx := newArtistAliasIndex([]model.ArtistAlias{
		{From: "mygo", To: "MyGO!!!!!"},
	})
	trackIdx := newTrackAliasIndex([]model.TrackAlias{
		// Registered using non-canonical artist name; index should normalize it via artistIdx.
		{Artist: "mygo", From: "Mayoiuta (TV Size)", To: "迷星叫"},
		{Artist: "MyGO!!!!!", From: "Mayoiuta", To: "Mayoiuta (TV Size)"},
	}, artistIdx)

	tests := []struct {
		name   string
		artist string
		title  string
		want   string
	}{
		{"direct match canonical artist", "MyGO!!!!!", "Mayoiuta (TV Size)", "迷星叫"},
		{"multi-hop track alias", "MyGO!!!!!", "mayoiuta", "迷星叫"},
		{"different artist does not match", "Ave Mujica", "Mayoiuta (TV Size)", "Mayoiuta (TV Size)"},
		{"empty title", "MyGO!!!!!", "   ", ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := trackIdx.resolve(tc.artist, tc.title); got != tc.want {
				t.Errorf("resolve(%q, %q) = %q, want %q", tc.artist, tc.title, got, tc.want)
			}
		})
	}
}
