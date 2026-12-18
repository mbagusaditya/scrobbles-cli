package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/repository"
)

const (
	defaultSuggestMinConfidence = 0.75
	defaultSuggestLimit         = 20
	durationMatchToleranceMs    = 3000
	minLevenshteinRunes         = 6
)

var exclusiveVersionKeywords = []string{
	"instrumental",
	"off vocal",
	"off-vocal",
	"karaoke",
	"acoustic",
	"live",
	"demo",
	"piano",
	"tv size",
	"tv ver",
	"short ver",
	"remix",
	"radio edit",
}

// AliasSuggestService detects candidate artist and track duplicate variants in local SQLite
// using normalized exact matching, suffix/bracket stripping, duration-aware containment,
// and Levenshtein similarity.
type AliasSuggestService struct {
	repo  *repository.AliasSuggestRepository
	alias *AliasService
}

func NewAliasSuggestService(repo *repository.AliasSuggestRepository, alias *AliasService) *AliasSuggestService {
	return &AliasSuggestService{
		repo:  repo,
		alias: alias,
	}
}

// Suggest scans local play counts and returns ranked alias rule candidates.
func (s *AliasSuggestService) Suggest(ctx context.Context, opts model.AliasSuggestOptions) ([]model.AliasSuggestion, error) {
	mode := strings.ToLower(strings.TrimSpace(opts.Type))
	if mode == "" {
		mode = "all"
	}
	if mode != "all" && mode != "artist" && mode != "track" {
		return nil, fmt.Errorf("invalid --type %q: must be one of all, artist, track", opts.Type)
	}

	minPlays := opts.MinPlays
	if minPlays < 1 {
		minPlays = 1
	}
	minConf := opts.MinConfidence
	if minConf <= 0 {
		minConf = defaultSuggestMinConfidence
	}
	limit := opts.Limit
	if limit < 0 {
		limit = defaultSuggestLimit
	}

	var suggestions []model.AliasSuggestion

	if mode == "all" || mode == "artist" {
		artistRows, err := s.repo.ListArtistPlayCounts(ctx)
		if err != nil {
			return nil, err
		}
		suggestions = append(suggestions, s.suggestArtists(artistRows, minPlays, minConf)...)
	}

	if mode == "all" || mode == "track" {
		trackRows, err := s.repo.ListTrackPlayCounts(ctx)
		if err != nil {
			return nil, err
		}
		artistFilter := strings.TrimSpace(opts.Artist)
		if artistFilter != "" && s.alias != nil {
			artistFilter = s.alias.ResolveArtistName(artistFilter)
		}
		suggestions = append(suggestions, s.suggestTracks(trackRows, artistFilter, minPlays, minConf)...)
	}

	sort.Slice(suggestions, func(i, j int) bool {
		if suggestions[i].Confidence != suggestions[j].Confidence {
			return suggestions[i].Confidence > suggestions[j].Confidence
		}
		if suggestions[i].FromPlays != suggestions[j].FromPlays {
			return suggestions[i].FromPlays > suggestions[j].FromPlays
		}
		if suggestions[i].Kind != suggestions[j].Kind {
			return suggestions[i].Kind < suggestions[j].Kind
		}
		return suggestions[i].From < suggestions[j].From
	})

	if limit > 0 && len(suggestions) > limit {
		return suggestions[:limit], nil
	}
	return suggestions, nil
}

func (s *AliasSuggestService) suggestArtists(rows []model.ArtistPlayCount, minPlays int, minConf float64) []model.AliasSuggestion {
	// Aggregate by canonical artist name so already-aliased variants are skipped.
	merged := make(map[string]int, len(rows))
	canonDisplay := make(map[string]string, len(rows))

	for _, r := range rows {
		name := strings.TrimSpace(r.Name)
		if s.alias != nil {
			name = s.alias.ResolveArtistName(name)
		}
		key := strings.ToLower(name)
		if key == "" {
			continue
		}
		merged[key] += r.Plays
		if _, ok := canonDisplay[key]; !ok {
			canonDisplay[key] = name
		}
	}

	items := make([]model.ArtistPlayCount, 0, len(merged))
	for key, plays := range merged {
		items = append(items, model.ArtistPlayCount{Name: canonDisplay[key], Plays: plays})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Plays != items[j].Plays {
			return items[i].Plays > items[j].Plays
		}
		return items[i].Name < items[j].Name
	})

	var out []model.AliasSuggestion
	seenFrom := make(map[string]struct{})

	for i := range len(items) {
		for j := i + 1; j < len(items); j++ {
			a, b := items[i], items[j]
			if b.Plays < minPlays {
				continue
			}

			reason, conf := scoreNamePair(a.Name, b.Name, 0, 0, false)
			if conf < minConf {
				continue
			}

			from, to, fromPlays, toPlays := pickCanonicalDirection(a.Name, a.Plays, b.Name, b.Plays)
			fromKey := strings.ToLower(from)
			if _, used := seenFrom[fromKey]; used || strings.EqualFold(from, to) {
				continue
			}
			seenFrom[fromKey] = struct{}{}

			out = append(out, model.AliasSuggestion{
				Kind:       "artist",
				From:       from,
				To:         to,
				FromPlays:  fromPlays,
				ToPlays:    toPlays,
				Reason:     reason,
				Confidence: conf,
			})
		}
	}

	return out
}

func (s *AliasSuggestService) suggestTracks(rows []model.TrackPlayCount, artistFilter string, minPlays int, minConf float64) []model.AliasSuggestion {
	type trackKey struct {
		artistKey string
		titleKey  string
	}
	type trackAgg struct {
		artist     string
		title      string
		plays      int
		durationMs int64
	}

	grouped := make(map[string][]trackAgg)
	aggIndex := make(map[trackKey]int)

	for _, r := range rows {
		canonArtist := strings.TrimSpace(r.Artist)
		if s.alias != nil {
			canonArtist = s.alias.ResolveArtistName(canonArtist)
		}
		if artistFilter != "" && !strings.EqualFold(canonArtist, artistFilter) {
			continue
		}

		canonTitle := strings.TrimSpace(r.Title)
		if s.alias != nil {
			canonTitle = s.alias.ResolveTrackTitle(canonArtist, canonTitle)
		}

		aKey := strings.ToLower(canonArtist)
		tKey := strings.ToLower(canonTitle)
		if aKey == "" || tKey == "" {
			continue
		}

		tk := trackKey{artistKey: aKey, titleKey: tKey}
		if idx, exists := aggIndex[tk]; exists {
			grouped[aKey][idx].plays += r.Plays
			if r.DurationMs > grouped[aKey][idx].durationMs {
				grouped[aKey][idx].durationMs = r.DurationMs
			}
			continue
		}

		aggIndex[tk] = len(grouped[aKey])
		grouped[aKey] = append(grouped[aKey], trackAgg{
			artist:     canonArtist,
			title:      canonTitle,
			plays:      r.Plays,
			durationMs: r.DurationMs,
		})
	}

	var out []model.AliasSuggestion
	for aKey, items := range grouped {
		sort.Slice(items, func(i, j int) bool {
			if items[i].plays != items[j].plays {
				return items[i].plays > items[j].plays
			}
			return items[i].title < items[j].title
		})

		seenFrom := make(map[string]struct{})
		for i := range len(items) {
			for j := i + 1; j < len(items); j++ {
				a, b := items[i], items[j]
				if b.plays < minPlays {
					continue
				}

				reason, conf := scoreNamePair(a.title, b.title, a.durationMs, b.durationMs, true)
				if conf < minConf {
					continue
				}

				from, to, fromPlays, toPlays := pickCanonicalDirection(a.title, a.plays, b.title, b.plays)
				fromKey := aKey + "\x00" + strings.ToLower(from)
				if _, used := seenFrom[fromKey]; used || strings.EqualFold(from, to) {
					continue
				}
				seenFrom[fromKey] = struct{}{}

				out = append(out, model.AliasSuggestion{
					Kind:       "track",
					Artist:     a.artist,
					From:       from,
					To:         to,
					FromPlays:  fromPlays,
					ToPlays:    toPlays,
					Reason:     reason,
					Confidence: conf,
				})
			}
		}
	}

	return out
}

func pickCanonicalDirection(nameA string, playsA int, nameB string, playsB int) (from, to string, fromPlays, toPlays int) {
	// Prefer the cleaner base title when one is clearly a suffixed/bracketed variant of the other.
	stripA := stripDecorations(nameA)
	stripB := stripDecorations(nameB)
	if strings.EqualFold(stripA, stripB) {
		aIsBase := strings.EqualFold(strings.TrimSpace(nameA), stripA)
		bIsBase := strings.EqualFold(strings.TrimSpace(nameB), stripB)
		if aIsBase && !bIsBase {
			return nameB, nameA, playsB, playsA
		}
		if bIsBase && !aIsBase {
			return nameA, nameB, playsA, playsB
		}
	}

	if playsA >= playsB {
		return nameB, nameA, playsB, playsA
	}
	return nameA, nameB, playsA, playsB
}

func scoreNamePair(a, b string, durA, durB int64, isTrack bool) (string, float64) {
	if strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b)) {
		return "", 0
	}

	if isTrack && hasConflictingVersionKeyword(a, b) {
		return "", 0
	}

	normA := normalizeForSuggest(a)
	normB := normalizeForSuggest(b)
	if normA == "" || normB == "" {
		return "", 0
	}

	// 1. Normalized exact match (width, case, extra whitespace)
	if normA == normB {
		return "normalized match", 0.95
	}

	// 2. Suffix / bracket stripping match
	stripA := normalizeForSuggest(stripDecorations(a))
	stripB := normalizeForSuggest(stripDecorations(b))
	if stripA != "" && stripA == stripB {
		return "suffix/bracket match", 0.90
	}

	// 3. Duration-verified containment (track only)
	if isTrack && durA > 0 && durB > 0 && absInt64(durA-durB) <= durationMatchToleranceMs {
		shortNorm, longNorm := normA, normB
		if len([]rune(shortNorm)) > len([]rune(longNorm)) {
			shortNorm, longNorm = longNorm, shortNorm
		}
		if len([]rune(shortNorm)) >= 3 && strings.Contains(longNorm, shortNorm) {
			return "containment + duration match", 0.82
		}
	}

	// 4. Normalized Levenshtein similarity for minor typos
	rA := []rune(normA)
	rB := []rune(normB)
	maxLen := max(len(rA), len(rB))
	minLen := min(len(rA), len(rB))
	if minLen >= minLevenshteinRunes {
		dist := levenshteinRunes(rA, rB)
		sim := 1.0 - float64(dist)/float64(maxLen)
		if sim >= 0.85 {
			return "similar spelling", min(0.84, sim)
		}
	}

	return "", 0
}

func normalizeForSuggest(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	prevSpace := true

	for _, r := range s {
		// Convert full-width ASCII variants (！..～) and ideographic space to half-width.
		if r >= 0xFF01 && r <= 0xFF5E {
			r -= 0xFEE0
		} else if r == 0x3000 {
			r = ' '
		}

		r = unicode.ToLower(r)
		if unicode.IsSpace(r) {
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
			continue
		}
		b.WriteRune(r)
		prevSpace = false
	}

	return strings.TrimSpace(b.String())
}

func stripDecorations(s string) string {
	clean := strings.TrimSpace(s)

	// Strip trailing bracketed segments: (...), [...], （...）, 【...】
	bracketPairs := [][2]string{
		{"(", ")"},
		{"[", "]"},
		{"（", "）"},
		{"【", "】"},
	}
	for {
		changed := false
		for _, pair := range bracketPairs {
			if strings.HasSuffix(clean, pair[1]) {
				if idx := strings.LastIndex(clean, pair[0]); idx > 0 {
					clean = strings.TrimSpace(clean[:idx])
					changed = true
				}
			}
		}
		if !changed {
			break
		}
	}

	// Strip trailing separator suffix such as " - KOKORO" or " / Romaji"
	for _, sep := range []string{" - ", " – ", " — ", " / "} {
		if idx := strings.Index(clean, sep); idx > 0 {
			clean = strings.TrimSpace(clean[:idx])
		}
	}

	return clean
}

func hasConflictingVersionKeyword(a, b string) bool {
	lowA := normalizeForSuggest(a)
	lowB := normalizeForSuggest(b)
	for _, kw := range exclusiveVersionKeywords {
		inA := strings.Contains(lowA, kw)
		inB := strings.Contains(lowB, kw)
		if inA != inB {
			return true
		}
	}
	return false
}

func levenshteinRunes(a, b []rune) int {
	if len(a) == 0 {
		return len(b)
	}
	if len(b) == 0 {
		return len(a)
	}

	prev := make([]int, len(b)+1)
	curr := make([]int, len(b)+1)
	for j := range len(b) + 1 {
		prev[j] = j
	}

	for i := 1; i <= len(a); i++ {
		curr[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			del := prev[j] + 1
			ins := curr[j-1] + 1
			sub := prev[j-1] + cost
			curr[j] = min(del, ins, sub)
		}
		prev, curr = curr, prev
	}

	return prev[len(b)]
}

func absInt64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}
