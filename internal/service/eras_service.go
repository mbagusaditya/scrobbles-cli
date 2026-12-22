package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/repository"
)

const (
	eraCompareTopN       = 5    // Top N tracks compared between consecutive periods
	eraSimilarityCutoff  = 0.40 // Jaccard similarity threshold to merge adjacent periods
	eraDefaultTopTracks  = 3
	eraMaxTopTracks      = 10
	eraSignatureMinPlays = 5 // Avoid letting 1-play outliers dominate lift ranking
)

type eraPeriodBucket struct {
	label        string
	startDate    time.Time
	endDate      time.Time
	totalPlays   int
	artistPlays  map[string]int
	artistNames  map[string]string
	trackPlays   map[string]int
	trackMeta    map[string]eraTrackMeta
	topTrackKeys map[string]struct{}
}

type eraTrackMeta struct {
	title  string
	artist string
}

// ErasService groups listening history into contiguous eras based on shifts in top tracks.
type ErasService struct {
	repo  repository.ErasRepository
	alias *AliasService
}

func NewErasService(repo repository.ErasRepository, alias *AliasService) *ErasService {
	return &ErasService{
		repo:  repo,
		alias: alias,
	}
}

func (s *ErasService) DetectEras(ctx context.Context, filter model.EraFilter) (*model.ErasResult, error) {
	if filter.Granularity != model.EraByWeek {
		filter.Granularity = model.EraByMonth
	}
	if filter.Top <= 0 {
		filter.Top = eraDefaultTopTracks
	} else if filter.Top > eraMaxTopTracks {
		filter.Top = eraMaxTopTracks
	}
	if filter.MinPlays < 0 {
		filter.MinPlays = 0
	}

	loc := time.Local
	bucketsByLabel := make(map[string]*eraPeriodBucket)
	var orderedLabels []string

	globalTrackPlays := make(map[string]int)
	globalTotalPlays := 0

	err := s.repo.StreamAllScrobbles(ctx, filter.From, filter.To, func(row repository.ErasScrobbleRow) error {
		canonicalArtist := s.resolveArtist(row.RawArtist)
		canonicalTitle := s.resolveTrack(canonicalArtist, row.RawTitle)
		playedAt := time.Unix(row.PlayedAt, 0).In(loc)

		label := eraBucketKey(playedAt, filter.Granularity)
		b, ok := bucketsByLabel[label]
		if !ok {
			b = &eraPeriodBucket{
				label:       label,
				startDate:   playedAt,
				endDate:     playedAt,
				artistPlays: make(map[string]int),
				artistNames: make(map[string]string),
				trackPlays:  make(map[string]int),
				trackMeta:   make(map[string]eraTrackMeta),
			}
			bucketsByLabel[label] = b
			orderedLabels = append(orderedLabels, label)
		}

		if playedAt.Before(b.startDate) {
			b.startDate = playedAt
		}
		if playedAt.After(b.endDate) {
			b.endDate = playedAt
		}

		b.totalPlays++
		globalTotalPlays++

		if canonicalArtist != "" {
			aKey := artistAliasKey(canonicalArtist)
			b.artistPlays[aKey]++
			if _, exists := b.artistNames[aKey]; !exists {
				b.artistNames[aKey] = canonicalArtist
			}
		}

		if canonicalTitle != "" {
			tKey := aliasKey(canonicalArtist, canonicalTitle)
			b.trackPlays[tKey]++
			if _, exists := b.trackMeta[tKey]; !exists {
				b.trackMeta[tKey] = eraTrackMeta{
					title:  canonicalTitle,
					artist: canonicalArtist,
				}
			}
			globalTrackPlays[tKey]++
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	res := &model.ErasResult{
		Granularity: filter.Granularity,
		MinPlays:    filter.MinPlays,
		TotalPlays:  globalTotalPlays,
	}

	if len(orderedLabels) == 0 {
		return res, nil
	}

	sort.Strings(orderedLabels)

	// Filter out sparse periods and compute each period's top-N track fingerprint
	var active []*eraPeriodBucket
	for _, label := range orderedLabels {
		b := bucketsByLabel[label]
		if filter.MinPlays > 0 && b.totalPlays < filter.MinPlays {
			res.SkippedCount++
			continue
		}
		b.topTrackKeys = topTrackKeySet(b.trackPlays, eraCompareTopN)
		active = append(active, b)
	}
	res.PeriodCount = len(active)

	if len(active) == 0 {
		return res, nil
	}

	// Merge consecutive periods whose top-N track sets have high Jaccard overlap
	var groups [][]*eraPeriodBucket
	current := []*eraPeriodBucket{active[0]}

	for i := 1; i < len(active); i++ {
		prev := active[i-1]
		cur := active[i]
		if jaccardSimilarity(prev.topTrackKeys, cur.topTrackKeys) >= eraSimilarityCutoff {
			current = append(current, cur)
		} else {
			groups = append(groups, current)
			current = []*eraPeriodBucket{cur}
		}
	}
	groups = append(groups, current)

	res.Eras = make([]model.Era, 0, len(groups))
	for idx, g := range groups {
		res.Eras = append(res.Eras, buildEraSummary(idx+1, g, globalTrackPlays, globalTotalPlays, filter.Top))
	}

	return res, nil
}

func buildEraSummary(index int, periods []*eraPeriodBucket, globalTrackPlays map[string]int, globalTotal int, topN int) model.Era {
	first := periods[0]
	last := periods[len(periods)-1]

	artistPlays := make(map[string]int)
	artistNames := make(map[string]string)
	trackPlays := make(map[string]int)
	trackMeta := make(map[string]eraTrackMeta)
	totalPlays := 0

	for _, p := range periods {
		totalPlays += p.totalPlays
		for k, v := range p.artistPlays {
			artistPlays[k] += v
			artistNames[k] = p.artistNames[k]
		}
		for k, v := range p.trackPlays {
			trackPlays[k] += v
			trackMeta[k] = p.trackMeta[k]
		}
	}

	topArtist := ""
	topArtistPlays := 0
	for k, v := range artistPlays {
		if v > topArtistPlays || (v == topArtistPlays && artistNames[k] < topArtist) {
			topArtistPlays = v
			topArtist = artistNames[k]
		}
	}
	topArtistPct := 0.0
	if totalPlays > 0 {
		topArtistPct = (float64(topArtistPlays) / float64(totalPlays)) * 100
	}

	allStats := make([]model.EraTrackStat, 0, len(trackPlays))
	for k, v := range trackPlays {
		meta := trackMeta[k]
		share := 0.0
		if totalPlays > 0 {
			share = float64(v) / float64(totalPlays)
		}
		lift := 1.0
		if gCount := globalTrackPlays[k]; gCount > 0 && globalTotal > 0 {
			globalShare := float64(gCount) / float64(globalTotal)
			if globalShare > 0 {
				lift = share / globalShare
			}
		}
		allStats = append(allStats, model.EraTrackStat{
			Title:       meta.title,
			Artist:      meta.artist,
			Plays:       v,
			SharePct:    share * 100,
			AllTimeLift: lift,
		})
	}

	// Top tracks by raw play count
	byPlays := make([]model.EraTrackStat, len(allStats))
	copy(byPlays, allStats)
	sort.Slice(byPlays, func(i, j int) bool {
		if byPlays[i].Plays != byPlays[j].Plays {
			return byPlays[i].Plays > byPlays[j].Plays
		}
		return byPlays[i].Title < byPlays[j].Title
	})
	if len(byPlays) > topN {
		byPlays = byPlays[:topN]
	}

	// Signature tracks by lift/over-index (requires minimum plays to filter noise)
	var sigCandidates []model.EraTrackStat
	minSigPlays := eraSignatureMinPlays
	if totalPlays < 20 {
		minSigPlays = 2
	}
	for _, st := range allStats {
		if st.Plays >= minSigPlays {
			sigCandidates = append(sigCandidates, st)
		}
	}
	sort.Slice(sigCandidates, func(i, j int) bool {
		if sigCandidates[i].AllTimeLift != sigCandidates[j].AllTimeLift {
			return sigCandidates[i].AllTimeLift > sigCandidates[j].AllTimeLift
		}
		return sigCandidates[i].Plays > sigCandidates[j].Plays
	})
	if len(sigCandidates) > topN {
		sigCandidates = sigCandidates[:topN]
	}

	return model.Era{
		Index:           index,
		StartLabel:      first.label,
		EndLabel:        last.label,
		StartDate:       first.startDate,
		EndDate:         last.endDate,
		PeriodCount:     len(periods),
		TotalPlays:      totalPlays,
		TopArtist:       topArtist,
		TopArtistPlays:  topArtistPlays,
		TopArtistPct:    topArtistPct,
		TopTracks:       byPlays,
		SignatureTracks: sigCandidates,
	}
}

func topTrackKeySet(counts map[string]int, limit int) map[string]struct{} {
	type kv struct {
		key   string
		plays int
	}
	list := make([]kv, 0, len(counts))
	for k, v := range counts {
		list = append(list, kv{key: k, plays: v})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].plays != list[j].plays {
			return list[i].plays > list[j].plays
		}
		return list[i].key < list[j].key
	})
	if len(list) > limit {
		list = list[:limit]
	}
	set := make(map[string]struct{}, len(list))
	for _, item := range list {
		set[item.key] = struct{}{}
	}
	return set
}

func jaccardSimilarity(a, b map[string]struct{}) float64 {
	if len(a) == 0 && len(b) == 0 {
		return 1.0
	}
	if len(a) == 0 || len(b) == 0 {
		return 0.0
	}
	intersection := 0
	for k := range a {
		if _, ok := b[k]; ok {
			intersection++
		}
	}
	union := len(a) + len(b) - intersection
	if union == 0 {
		return 0.0
	}
	return float64(intersection) / float64(union)
}

func eraBucketKey(t time.Time, gran model.EraGranularity) string {
	if gran == model.EraByWeek {
		y, w := t.ISOWeek()
		return fmt.Sprintf("%04d-W%02d", y, w)
	}
	return t.Format("2006-01")
}

func (s *ErasService) resolveArtist(artist string) string {
	if s.alias != nil {
		return s.alias.ResolveArtistName(artist)
	}
	return strings.TrimSpace(artist)
}

func (s *ErasService) resolveTrack(artist, title string) string {
	if s.alias != nil {
		return s.alias.ResolveTrackTitle(artist, title)
	}
	return strings.TrimSpace(title)
}
