package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/repository"
	"github.com/mbagusaditya/scrobbles-cli/internal/textutil"
)

const (
	TrajectoryDormantDays   = 60
	TrajectoryResurgeGap    = 30
	trajectoryPeakRatio     = 0.90
	trajectoryRisingRatio   = 1.20
	trajectoryCoolingRatio  = 0.80
	trajectoryFuzzyMinScore = 0.45
	trajectoryFuzzyMaxItems = 5
)

type trajectoryEntity struct {
	name   string
	detail string
	plays  []time.Time
}

// TrajectoryService computes lifecycle metrics, streaks, timeline buckets, and momentum status.
type TrajectoryService struct {
	repo  repository.TrajectoryRepository
	alias *AliasService
}

func NewTrajectoryService(repo repository.TrajectoryRepository, alias *AliasService) *TrajectoryService {
	return &TrajectoryService{
		repo:  repo,
		alias: alias,
	}
}

func (s *TrajectoryService) GetTrajectory(ctx context.Context, filter model.TrajectoryFilter) (*model.TrajectoryResult, error) {
	query := strings.TrimSpace(filter.Query)
	if query == "" {
		return nil, fmt.Errorf("target name cannot be empty")
	}
	if filter.Granularity != model.TrajectoryByWeek {
		filter.Granularity = model.TrajectoryByMonth
	}

	refNow := filter.Now
	if refNow.IsZero() {
		refNow = time.Now()
	}
	loc := refNow.Location()

	hasCutoff := !filter.AsOf.IsZero()
	if hasCutoff {
		refNow = filter.AsOf.In(loc)
	}

	targetArtistHint := ""
	if strings.TrimSpace(filter.ArtistHint) != "" {
		targetArtistHint = s.resolveArtist(filter.ArtistHint)
	}

	resolvedQuery := query
	if filter.Target == model.TrajectoryTargetArtist {
		resolvedQuery = s.resolveArtist(query)
	} else if targetArtistHint != "" {
		resolvedQuery = s.resolveTrack(targetArtistHint, query)
	}

	artists := make(map[string]*trajectoryEntity)
	tracks := make(map[string]*trajectoryEntity)

	err := s.repo.StreamAllScrobbles(ctx, func(row repository.TrajectoryScrobbleRow) error {
		playedAt := time.Unix(row.PlayedAt, 0).In(loc)
		if !filter.From.IsZero() && playedAt.Before(filter.From) {
			return nil
		}
		if hasCutoff && playedAt.After(refNow) {
			return nil
		}

		canonicalArtist := s.resolveArtist(row.RawArtist)
		canonicalTitle := s.resolveTrack(canonicalArtist, row.RawTitle)

		if canonicalArtist != "" {
			aKey := artistAliasKey(canonicalArtist)
			if info, ok := artists[aKey]; ok {
				info.plays = append(info.plays, playedAt)
			} else {
				artists[aKey] = &trajectoryEntity{
					name:  canonicalArtist,
					plays: []time.Time{playedAt},
				}
			}
		}

		if canonicalTitle != "" {
			tKey := aliasKey(canonicalArtist, canonicalTitle)
			if info, ok := tracks[tKey]; ok {
				info.plays = append(info.plays, playedAt)
			} else {
				tracks[tKey] = &trajectoryEntity{
					name:   canonicalTitle,
					detail: canonicalArtist,
					plays:  []time.Time{playedAt},
				}
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	res := &model.TrajectoryResult{
		Target:      filter.Target,
		Granularity: filter.Granularity,
		AsOf:        filter.AsOf,
	}

	var matched *trajectoryEntity

	if filter.Target == model.TrajectoryTargetArtist {
		aKey := artistAliasKey(resolvedQuery)
		if info, ok := artists[aKey]; ok {
			matched = info
		} else {
			res.Suggestions = suggestArtists(query, artists)
			return res, nil
		}
	} else {
		var exactMatches []*trajectoryEntity
		for _, info := range tracks {
			if targetArtistHint != "" && !strings.EqualFold(info.detail, targetArtistHint) {
				continue
			}
			targetTitle := resolvedQuery
			if targetArtistHint == "" {
				targetTitle = s.resolveTrack(info.detail, query)
			}
			if strings.EqualFold(info.name, targetTitle) {
				exactMatches = append(exactMatches, info)
			}
		}

		if len(exactMatches) > 1 {
			sort.Slice(exactMatches, func(i, j int) bool {
				return strings.ToLower(exactMatches[i].detail) < strings.ToLower(exactMatches[j].detail)
			})
			for _, m := range exactMatches {
				res.Ambiguous = append(res.Ambiguous, model.TrajectorySuggestion{
					Name:   m.name,
					Detail: m.detail,
				})
			}
			return res, nil
		}

		if len(exactMatches) == 1 {
			matched = exactMatches[0]
		} else {
			res.Suggestions = suggestTracks(query, targetArtistHint, tracks)
			return res, nil
		}
	}

	res.Found = true
	res.Name = matched.name
	res.Detail = matched.detail
	res.TotalPlays = len(matched.plays)
	res.FirstPlay = matched.plays[0]
	res.LastPlay = matched.plays[len(matched.plays)-1]

	daysSince := int(refNow.Sub(res.LastPlay).Hours() / 24)
	if daysSince < 0 {
		daysSince = 0
	}
	res.DaysSinceLast = daysSince

	// Longest streak of consecutive calendar days with >= 1 play
	res.LongestStreakDays, res.StreakStart, res.StreakEnd = computeLongestStreak(matched.plays, loc)

	// Build timeline buckets and peak period
	res.Buckets, res.PeakLabel, res.PeakPlays = buildTimelineBuckets(matched.plays, filter.Granularity, loc)

	// Peak monthly plays & peak rolling 30-day window
	res.PeakMonthPlays = peakMonthlyCount(matched.plays)
	res.PeakRolling30Plays = peakRolling30Count(matched.plays)

	// 30-day rolling windows and prior dormancy gap check
	last30Start := refNow.AddDate(0, 0, -30)
	prev30Start := refNow.AddDate(0, 0, -60)

	var last30Count, prev30Count int
	var hasRecentResurgeGap bool
	for i, t := range matched.plays {
		if !t.Before(last30Start) {
			last30Count++
			if i > 0 {
				gapDays := t.Sub(matched.plays[i-1]).Hours() / 24
				if gapDays >= TrajectoryResurgeGap {
					hasRecentResurgeGap = true
				}
			}
		} else if !t.Before(prev30Start) {
			prev30Count++
		}
	}
	res.Last30Plays = last30Count
	res.Prev30Plays = prev30Count

	res.Status = classifyMomentum(res.DaysSinceLast, last30Count, prev30Count, res.PeakRolling30Plays, hasRecentResurgeGap)
	return res, nil
}

func classifyMomentum(daysSinceLast, last30, prev30, peakRolling30 int, resurgeGap bool) model.TrajectoryStatus {
	if daysSinceLast >= TrajectoryDormantDays {
		return model.StatusDormant
	}
	if peakRolling30 > 0 && float64(last30) >= float64(peakRolling30)*trajectoryPeakRatio {
		return model.StatusPeak
	}
	if resurgeGap && last30 > 0 {
		return model.StatusResurging
	}
	if last30 > 0 && (prev30 == 0 || float64(last30) > float64(prev30)*trajectoryRisingRatio) {
		return model.StatusRising
	}
	if last30 > 0 && float64(last30) >= float64(prev30)*trajectoryCoolingRatio {
		return model.StatusSteady
	}
	return model.StatusCoolingDown
}

func peakRolling30Count(plays []time.Time) int {
	peak := 0
	left := 0
	for right := 0; right < len(plays); right++ {
		windowStart := plays[right].AddDate(0, 0, -30)
		for left < right && plays[left].Before(windowStart) {
			left++
		}
		if count := right - left + 1; count > peak {
			peak = count
		}
	}
	return peak
}

func computeLongestStreak(plays []time.Time, loc *time.Location) (bestLen int, bestStart, bestEnd time.Time) {
	if len(plays) == 0 {
		return 0, time.Time{}, time.Time{}
	}

	var uniqueDays []time.Time
	lastKey := ""
	for _, p := range plays {
		local := p.In(loc)
		key := local.Format("2006-01-02")
		if key == lastKey {
			continue
		}
		lastKey = key
		uniqueDays = append(uniqueDays, time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc))
	}

	curLen := 1
	curStart := uniqueDays[0]
	bestLen = 1
	bestStart = uniqueDays[0]
	bestEnd = uniqueDays[0]

	for i := 1; i < len(uniqueDays); i++ {
		nextExpected := uniqueDays[i-1].AddDate(0, 0, 1)
		if uniqueDays[i].Equal(nextExpected) {
			curLen++
		} else {
			curLen = 1
			curStart = uniqueDays[i]
		}
		if curLen > bestLen {
			bestLen = curLen
			bestStart = curStart
			bestEnd = uniqueDays[i]
		}
	}

	return bestLen, bestStart, bestEnd
}

func peakMonthlyCount(plays []time.Time) int {
	counts := make(map[string]int)
	peak := 0
	for _, p := range plays {
		k := p.Format("2006-01")
		counts[k]++
		if counts[k] > peak {
			peak = counts[k]
		}
	}
	return peak
}

func buildTimelineBuckets(plays []time.Time, gran model.TrajectoryGranularity, loc *time.Location) ([]model.TrajectoryBucket, string, int) {
	if len(plays) == 0 {
		return nil, "", 0
	}

	counts := make(map[string]int)
	for _, p := range plays {
		counts[bucketKey(p.In(loc), gran)]++
	}

	first := plays[0].In(loc)
	last := plays[len(plays)-1].In(loc)

	var buckets []model.TrajectoryBucket
	cumulative := 0
	peakLabel := ""
	peakPlays := 0

	if gran == model.TrajectoryByWeek {
		cur := isoWeekStart(first, loc)
		end := isoWeekStart(last, loc)
		for !cur.After(end) {
			label := bucketKey(cur, model.TrajectoryByWeek)
			c := counts[label]
			cumulative += c
			if c > peakPlays {
				peakPlays = c
				peakLabel = label
			}
			buckets = append(buckets, model.TrajectoryBucket{
				Label:      label,
				Plays:      c,
				Cumulative: cumulative,
			})
			cur = cur.AddDate(0, 0, 7)
		}
		return buckets, peakLabel, peakPlays
	}

	cur := time.Date(first.Year(), first.Month(), 1, 0, 0, 0, 0, loc)
	end := time.Date(last.Year(), last.Month(), 1, 0, 0, 0, 0, loc)
	for !cur.After(end) {
		label := cur.Format("2006-01")
		c := counts[label]
		cumulative += c
		if c > peakPlays {
			peakPlays = c
			peakLabel = label
		}
		buckets = append(buckets, model.TrajectoryBucket{
			Label:      label,
			Plays:      c,
			Cumulative: cumulative,
		})
		cur = cur.AddDate(0, 1, 0)
	}
	return buckets, peakLabel, peakPlays
}

func bucketKey(t time.Time, gran model.TrajectoryGranularity) string {
	if gran == model.TrajectoryByWeek {
		y, w := t.ISOWeek()
		return fmt.Sprintf("%04d-W%02d", y, w)
	}
	return t.Format("2006-01")
}

func isoWeekStart(t time.Time, loc *time.Location) time.Time {
	wd := int(t.Weekday())
	if wd == 0 {
		wd = 7
	}
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
	return d.AddDate(0, 0, -(wd - 1))
}

func suggestArtists(query string, artists map[string]*trajectoryEntity) []model.TrajectorySuggestion {
	var names []string
	for _, info := range artists {
		names = append(names, info.name)
	}
	sort.Strings(names)
	matches := textutil.FuzzyMatch(query, names, textutil.FuzzyOptions{
		MaxResults: trajectoryFuzzyMaxItems,
		MinScore:   trajectoryFuzzyMinScore,
	})
	res := make([]model.TrajectorySuggestion, 0, len(matches))
	for _, m := range matches {
		res = append(res, model.TrajectorySuggestion{Name: m.Value})
	}
	return res
}

func suggestTracks(query, artistHint string, tracks map[string]*trajectoryEntity) []model.TrajectorySuggestion {
	type cand struct {
		title  string
		artist string
	}
	var cands []cand
	for _, info := range tracks {
		if artistHint != "" && !strings.EqualFold(info.detail, artistHint) {
			continue
		}
		cands = append(cands, cand{title: info.name, artist: info.detail})
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].title != cands[j].title {
			return cands[i].title < cands[j].title
		}
		return cands[i].artist < cands[j].artist
	})

	titles := make([]string, len(cands))
	for i, c := range cands {
		titles[i] = c.title
	}

	matches := textutil.FuzzyMatch(query, titles, textutil.FuzzyOptions{
		MaxResults: trajectoryFuzzyMaxItems,
		MinScore:   trajectoryFuzzyMinScore,
	})
	res := make([]model.TrajectorySuggestion, 0, len(matches))
	for _, m := range matches {
		res = append(res, model.TrajectorySuggestion{
			Name:   cands[m.Index].title,
			Detail: cands[m.Index].artist,
		})
	}
	return res
}

func (s *TrajectoryService) resolveArtist(artist string) string {
	if s.alias != nil {
		return s.alias.ResolveArtistName(artist)
	}
	return strings.TrimSpace(artist)
}

func (s *TrajectoryService) resolveTrack(artist, title string) string {
	if s.alias != nil {
		return s.alias.ResolveTrackTitle(artist, title)
	}
	return strings.TrimSpace(title)
}
