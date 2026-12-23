package textutil

import (
	"testing"
)

func TestDamerauLevenshteinRunes(t *testing.T) {
	tests := []struct {
		name string
		a    string
		b    string
		want int
	}{
		{"identical", "mygo", "mygo", 0},
		{"empty first", "", "abc", 3},
		{"empty second", "abc", "", 3},
		{"single substitution", "cat", "bat", 1},
		{"single insertion", "cat", "cart", 1},
		{"single deletion", "cart", "cat", 1},
		{"adjacent transposition", "teh", "the", 1},
		{"cjk single char diff", "迷星叫", "迷星唱", 1},
		{"cjk identical", "潜在表明", "潜在表明", 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := DamerauLevenshteinRunes([]rune(tc.a), []rune(tc.b))
			if got != tc.want {
				t.Errorf("DamerauLevenshteinRunes(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
			}
		})
	}
}

func TestFuzzyMatch_TiersAndRanking(t *testing.T) {
	candidates := []string{
		"MyGO!!!!!",
		"MyGO",
		"MyG0!!!!!",
		"Ave Mujica",
		"  ",
		"kessoku band",
	}

	matches := FuzzyMatch("mygo!!!!!", candidates, FuzzyOptions{
		MaxResults: 5,
		MinScore:   0.45,
	})

	if len(matches) < 3 {
		t.Fatalf("expected at least 3 matches, got %d: %+v", len(matches), matches)
	}

	// Tier 1: exact case-insensitive
	if matches[0].Value != "MyGO!!!!!" || matches[0].Kind != MatchExactInsensitive || matches[0].Score != 1.0 {
		t.Errorf("match[0] = %+v, want exact match MyGO!!!!!", matches[0])
	}

	// Tier 2: substring ("MyGO" is contained in "mygo!!!!!")
	if matches[1].Value != "MyGO" || matches[1].Kind != MatchSubstring {
		t.Errorf("match[1] = %+v, want substring match MyGO", matches[1])
	}

	// Tier 3: fuzzy ("MyG0!!!!!")
	if matches[2].Value != "MyG0!!!!!" || matches[2].Kind != MatchFuzzy {
		t.Errorf("match[2] = %+v, want fuzzy match MyG0!!!!!", matches[2])
	}
}

func TestFuzzyMatch_CJKAndOptions(t *testing.T) {
	t.Run("cjk fuzzy match", func(t *testing.T) {
		candidates := []string{"迷星叫", "潜在表明", "名無声", "春日影"}
		matches := FuzzyMatch("迷星唱", candidates, FuzzyOptions{MinScore: 0.6})
		if len(matches) != 1 || matches[0].Value != "迷星叫" {
			t.Fatalf("expected single match 迷星叫, got %+v", matches)
		}
	})

	t.Run("max results limit", func(t *testing.T) {
		candidates := []string{"track 1", "track 2", "track 3", "track 4"}
		matches := FuzzyMatch("track", candidates, FuzzyOptions{MaxResults: 2})
		if len(matches) != 2 {
			t.Fatalf("expected 2 matches, got %d", len(matches))
		}
	})

	t.Run("empty query or candidates", func(t *testing.T) {
		if got := FuzzyMatch("   ", []string{"a"}, FuzzyOptions{}); got != nil {
			t.Errorf("expected nil for blank query, got %+v", got)
		}
		if got := FuzzyMatch("a", nil, FuzzyOptions{}); got != nil {
			t.Errorf("expected nil for empty candidates, got %+v", got)
		}
	})
}
