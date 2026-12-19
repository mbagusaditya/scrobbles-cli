package textutil

import (
	"sort"
	"strings"
)

// MatchKind indicates which tier of the 3-layer matcher produced a result.
type MatchKind int

const (
	MatchExactInsensitive MatchKind = iota
	MatchSubstring
	MatchFuzzy
)

// Match holds a ranked fuzzy search result.
type Match struct {
	Value string
	Index int
	Score float64
	Kind  MatchKind
}

// FuzzyOptions configures result count and minimum similarity threshold.
type FuzzyOptions struct {
	MaxResults int
	MinScore   float64 // 0.0–1.0 threshold for Damerau-Levenshtein tier
}

// FuzzyMatch ranks candidate strings against query using 3 tiers:
//  1. Case-insensitive exact match (strings.EqualFold)
//  2. Case-insensitive substring match (strings.Contains)
//  3. Rune-based Damerau-Levenshtein similarity (safe for CJK/UTF-8)
func FuzzyMatch(query string, candidates []string, opts FuzzyOptions) []Match {
	q := strings.TrimSpace(query)
	if q == "" || len(candidates) == 0 {
		return nil
	}
	if opts.MaxResults <= 0 {
		opts.MaxResults = 5
	}
	if opts.MinScore <= 0 {
		opts.MinScore = 0.45
	}

	qLower := strings.ToLower(q)
	qRunes := []rune(qLower)

	var matches []Match
	for i, c := range candidates {
		cTrim := strings.TrimSpace(c)
		if cTrim == "" {
			continue
		}
		cLower := strings.ToLower(cTrim)

		// Tier 1: Case-insensitive exact match
		if strings.EqualFold(q, cTrim) {
			matches = append(matches, Match{
				Value: c,
				Index: i,
				Score: 1.0,
				Kind:  MatchExactInsensitive,
			})
			continue
		}

		// Tier 2: Substring match
		if strings.Contains(cLower, qLower) || strings.Contains(qLower, cLower) {
			ratio := float64(min(len([]rune(qLower)), len([]rune(cLower)))) / float64(max(len([]rune(qLower)), len([]rune(cLower))))
			matches = append(matches, Match{
				Value: c,
				Index: i,
				Score: 0.70 + (0.29 * ratio),
				Kind:  MatchSubstring,
			})
			continue
		}

		// Tier 3: Rune-based Damerau-Levenshtein similarity
		cRunes := []rune(cLower)
		dist := DamerauLevenshteinRunes(qRunes, cRunes)
		maxLen := max(len(qRunes), len(cRunes))
		if maxLen == 0 {
			continue
		}
		score := 1.0 - float64(dist)/float64(maxLen)
		if score >= opts.MinScore {
			matches = append(matches, Match{
				Value: c,
				Index: i,
				Score: score,
				Kind:  MatchFuzzy,
			})
		}
	}

	sort.Slice(matches, func(i, j int) bool {
		if matches[i].Kind != matches[j].Kind {
			return matches[i].Kind < matches[j].Kind
		}
		if matches[i].Score != matches[j].Score {
			return matches[i].Score > matches[j].Score
		}
		return matches[i].Value < matches[j].Value
	})

	if len(matches) > opts.MaxResults {
		matches = matches[:opts.MaxResults]
	}
	return matches
}

// DamerauLevenshteinRunes computes the optimal string alignment distance between
// two rune slices (handles insertions, deletions, substitutions, and adjacent transpositions).
func DamerauLevenshteinRunes(a, b []rune) int {
	lenA, lenB := len(a), len(b)
	if lenA == 0 {
		return lenB
	}
	if lenB == 0 {
		return lenA
	}

	dp := make([][]int, lenA+1)
	for i := range dp {
		dp[i] = make([]int, lenB+1)
		dp[i][0] = i
	}
	for j := 0; j <= lenB; j++ {
		dp[0][j] = j
	}

	for i := 1; i <= lenA; i++ {
		for j := 1; j <= lenB; j++ {
			cost := 0
			if a[i-1] != b[j-1] {
				cost = 1
			}
			val := min(
				dp[i-1][j]+1,      // deletion
				dp[i][j-1]+1,      // insertion
				dp[i-1][j-1]+cost, // substitution
			)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				val = min(val, dp[i-2][j-2]+1) // transposition
			}
			dp[i][j] = val
		}
	}
	return dp[lenA][lenB]
}
