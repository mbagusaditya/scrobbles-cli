package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/repository"
)

const (
	fallbackTrackDurationMs int64         = 210_000 // 3.5 minutes when actual track duration is unavailable
	sessionMaxIdleGap       time.Duration = 15 * time.Minute
)

type StatsService struct {
	statsRepo repository.StatsRepository
	trackRepo repository.TrackRepository
	alias     *AliasService
}

func NewStatsService(statsRepo repository.StatsRepository, trackRepo repository.TrackRepository, alias *AliasService) *StatsService {
	return &StatsService{
		statsRepo: statsRepo,
		trackRepo: trackRepo,
		alias:     alias,
	}
}

func ParseStatsGranularity(raw string) (model.StatsGranularity, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return model.StatsGranularityAuto, nil
	case "hour", "hourly", "h":
		return model.StatsGranularityHour, nil
	case "day", "daily", "d":
		return model.StatsGranularityDay, nil
	case "week", "weekly", "w":
		return model.StatsGranularityWeek, nil
	case "month", "monthly", "m":
		return model.StatsGranularityMonth, nil
	case "year", "yearly", "y":
		return model.StatsGranularityYear, nil
	default:
		return "", fmt.Errorf("invalid --by %q: must be one of hour, day, week, month, or year", raw)
	}
}

func (s *StatsService) GetStats(ctx context.Context, filter model.StatsFilter) (*model.StatsResult, error) {
	granularity, err := ParseStatsGranularity(string(filter.By))
	if err != nil {
		return nil, err
	}

	// Early validation when explicit bounds are already known before querying.
	if !filter.From.IsZero() && !filter.To.IsZero() && granularity != model.StatsGranularityAuto {
		if _, err := resolveStatsGranularity(granularity, filter.From, filter.To); err != nil {
			return nil, err
		}
	}

	durationMap := s.loadDurationMap(ctx)

	artistCounts := make(map[string]int)
	artistNames := make(map[string]string)
	albumSet := make(map[string]struct{})
	trackCounts := make(map[string]int)
	trackMeta := make(map[string][2]string) // [0]=title, [1]=artist

	hourSlotCounts := make(map[string]int)
	dayCounts := make(map[string]int)
	weekCounts := make(map[string]int)
	monthCounts := make(map[string]int)
	yearCounts := make(map[int]int)
	hourOfDayCounts := make(map[int]int)
	var weekdayCounts [7]int // 0=Mon .. 6=Sun
	var daypartCounts [4]int // 0=Morning, 1=Afternoon, 2=Evening, 3=Night

	var totalScrobbles, actualDurationCount int
	var totalDurationMs int64
	var firstPlayed, lastPlayed time.Time

	var curSession, bestSession model.StatsSessionHighlight

	err = s.statsRepo.StreamScrobbleRows(ctx, filter.From, filter.To, func(row repository.ScrobbleStatRow) error {
		t := time.Unix(row.PlayedAt, 0).Local()
		if totalScrobbles == 0 {
			firstPlayed = t
		}
		lastPlayed = t
		totalScrobbles++

		canonicalArtist := s.resolveArtist(row.RawArtist)
		canonicalTitle := s.resolveTrack(canonicalArtist, row.RawTitle)
		normArtist := normalizeKey(canonicalArtist)
		normAlbum := normalizeKey(row.RawAlbum)
		normTitle := normalizeKey(canonicalTitle)
		trackKey := normArtist + "\x00" + normTitle

		trackDurMs := fallbackTrackDurationMs
		if durMs, ok := durationMap[trackKey]; ok && durMs > 0 {
			trackDurMs = durMs
			actualDurationCount++
		}
		totalDurationMs += trackDurMs

		if normArtist != "" {
			artistCounts[normArtist]++
			if _, exists := artistNames[normArtist]; !exists {
				artistNames[normArtist] = canonicalArtist
			}
		}
		if normAlbum != "" {
			albumSet[normArtist+"\x00"+normAlbum] = struct{}{}
		}
		if normTitle != "" {
			trackCounts[trackKey]++
			if _, exists := trackMeta[trackKey]; !exists {
				trackMeta[trackKey] = [2]string{canonicalTitle, canonicalArtist}
			}
		}

		// Continuous listening session tracking (idle gap <= 15 minutes between tracks)
		trackEnd := t.Add(time.Duration(trackDurMs) * time.Millisecond)
		if curSession.Plays == 0 {
			curSession = model.StatsSessionHighlight{
				Plays:      1,
				DurationMs: trackDurMs,
				Start:      t,
				End:        trackEnd,
			}
		} else if t.Sub(curSession.End) <= sessionMaxIdleGap {
			curSession.Plays++
			curSession.DurationMs += trackDurMs
			if trackEnd.After(curSession.End) {
				curSession.End = trackEnd
			}
		} else {
			if isBetterSession(curSession, bestSession) {
				bestSession = curSession
			}
			curSession = model.StatsSessionHighlight{
				Plays:      1,
				DurationMs: trackDurMs,
				Start:      t,
				End:        trackEnd,
			}
		}

		hourSlotCounts[t.Format("2006-01-02 15")]++
		dayCounts[t.Format("2006-01-02")]++
		isoYear, isoWeek := t.ISOWeek()
		weekCounts[fmt.Sprintf("%04d-W%02d", isoYear, isoWeek)]++
		monthCounts[t.Format("2006-01")]++
		yearCounts[t.Year()]++

		hr := t.Hour()
		hourOfDayCounts[hr]++
		daypartCounts[classifyDaypart(hr)]++

		monIdx := (int(t.Weekday()) + 6) % 7
		weekdayCounts[monIdx]++

		return nil
	})
	if err != nil {
		return nil, err
	}

	if totalScrobbles == 0 {
		return &model.StatsResult{}, nil
	}

	if isBetterSession(curSession, bestSession) {
		bestSession = curSession
	}

	activeDays := len(dayCounts)
	activeHours := len(hourSlotCounts)
	rangeStart, rangeEnd := firstPlayed, lastPlayed
	if !filter.From.IsZero() {
		rangeStart = filter.From
	}
	if !filter.To.IsZero() {
		rangeEnd = filter.To
	}

	resolvedBy, err := resolveStatsGranularity(granularity, rangeStart, rangeEnd)
	if err != nil {
		return nil, err
	}

	totalDays := max(calcInclusiveCalendarDays(rangeStart, rangeEnd), activeDays)

	peakDay, peakDayHits := findPeak(dayCounts)
	peakHour, _ := findPeak(hourOfDayCounts)

	var repeatRatio float64
	if len(trackCounts) > 0 {
		repeatRatio = float64(totalScrobbles) / float64(len(trackCounts))
	}

	topArtistKey, topArtistHits := findTopEntity(artistCounts, artistNames)
	var topArtist model.StatsShareHighlight
	if topArtistHits > 0 {
		topArtist = model.StatsShareHighlight{
			Name:     artistNames[topArtistKey],
			Count:    topArtistHits,
			SharePct: (float64(topArtistHits) / float64(totalScrobbles)) * 100.0,
		}
	}

	topTrackKey, topTrackHits := findTopTrack(trackCounts, trackMeta)
	var topTrack model.StatsShareHighlight
	if topTrackHits > 0 {
		meta := trackMeta[topTrackKey]
		topTrack = model.StatsShareHighlight{
			Name:     meta[0],
			Detail:   meta[1],
			Count:    topTrackHits,
			SharePct: (float64(topTrackHits) / float64(totalScrobbles)) * 100.0,
		}
	}

	dayparts := []model.StatsBreakdownBucket{
		{Label: "Morning (05-11)", Count: daypartCounts[0]},
		{Label: "Afternoon (12-17)", Count: daypartCounts[1]},
		{Label: "Evening (18-20)", Count: daypartCounts[2]},
		{Label: "Night (21-04)", Count: daypartCounts[3]},
	}

	var dayOfWeek []model.StatsBreakdownBucket
	if totalDays > 1 {
		weekdayLabels := [7]string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}
		dayOfWeek = make([]model.StatsBreakdownBucket, 7)
		for i, lbl := range weekdayLabels {
			dayOfWeek[i] = model.StatsBreakdownBucket{
				Label: lbl,
				Count: weekdayCounts[i],
			}
		}
	}

	breakdownTitle, breakdown := buildStatsBreakdown(
		resolvedBy,
		rangeStart,
		rangeEnd,
		hourSlotCounts,
		dayCounts,
		weekCounts,
		monthCounts,
		yearCounts,
	)

	return &model.StatsResult{
		TotalScrobbles:      totalScrobbles,
		TotalArtists:        len(artistCounts),
		TotalAlbums:         len(albumSet),
		TotalTracks:         len(trackCounts),
		TotalDurationMs:     totalDurationMs,
		ActualDurationCount: actualDurationCount,
		ActualDurationRatio: (float64(actualDurationCount) / float64(totalScrobbles)) * 100.0,
		TopArtist:           topArtist,
		TopTrack:            topTrack,
		FirstScrobble:       firstPlayed,
		LastScrobble:        lastPlayed,
		ActiveHours:         activeHours,
		ActiveDays:          activeDays,
		TotalDays:           totalDays,
		AvgPerDay:           float64(totalScrobbles) / float64(activeDays),
		PeakDayDate:         peakDay,
		PeakDayHits:         peakDayHits,
		PeakHour:            peakHour,
		RepeatRatio:         repeatRatio,
		LongestSession:      bestSession,
		Dayparts:            dayparts,
		DayOfWeek:           dayOfWeek,
		BreakdownTitle:      breakdownTitle,
		Breakdown:           breakdown,
	}, nil
}

func classifyDaypart(hour int) int {
	switch {
	case hour >= 5 && hour <= 11:
		return 0 // Morning
	case hour >= 12 && hour <= 17:
		return 1 // Afternoon
	case hour >= 18 && hour <= 20:
		return 2 // Evening
	default:
		return 3 // Night (21:00 - 04:59)
	}
}

func isBetterSession(candidate, current model.StatsSessionHighlight) bool {
	if candidate.Plays != current.Plays {
		return candidate.Plays > current.Plays
	}
	return candidate.DurationMs > current.DurationMs
}

func findTopEntity(counts map[string]int, names map[string]string) (string, int) {
	var bestKey string
	var bestVal int
	for k, v := range counts {
		if v > bestVal || (v == bestVal && v > 0 && strings.ToLower(names[k]) < strings.ToLower(names[bestKey])) {
			bestKey, bestVal = k, v
		}
	}
	return bestKey, bestVal
}

func findTopTrack(counts map[string]int, meta map[string][2]string) (string, int) {
	var bestKey string
	var bestVal int
	for k, v := range counts {
		if v > bestVal || (v == bestVal && v > 0 && strings.ToLower(meta[k][0]) < strings.ToLower(meta[bestKey][0])) {
			bestKey, bestVal = k, v
		}
	}
	return bestKey, bestVal
}

func resolveStatsGranularity(requested model.StatsGranularity, rangeStart, rangeEnd time.Time) (model.StatsGranularity, error) {
	spanDays := calcInclusiveCalendarDays(rangeStart, rangeEnd)
	spanYears := rangeEnd.Year() - rangeStart.Year() + 1

	if requested == model.StatsGranularityAuto {
		switch {
		case spanDays <= 1:
			return model.StatsGranularityHour, nil
		case spanDays <= 62:
			return model.StatsGranularityDay, nil
		case spanDays <= 1096: // Up to 3 years -> monthly bars
			return model.StatsGranularityMonth, nil
		default:
			return model.StatsGranularityYear, nil
		}
	}

	switch requested {
	case model.StatsGranularityHour:
		if spanDays > 3 {
			return "", fmt.Errorf("--by hour is limited to ranges up to 3 days (selected range: %d days); use --by day instead", spanDays)
		}
	case model.StatsGranularityDay:
		if spanDays < 2 {
			return "", fmt.Errorf("--by day requires a range of at least 2 days; use --by hour for a single day")
		}
		if spanDays > 62 {
			return "", fmt.Errorf("--by day is limited to ranges up to 62 days (selected range: %d days); use --by week or --by month instead", spanDays)
		}
	case model.StatsGranularityWeek:
		if spanDays < 7 {
			return "", fmt.Errorf("--by week requires a range of at least 7 days (selected range: %d days); use --by day instead", spanDays)
		}
		if spanDays > 732 {
			return "", fmt.Errorf("--by week is limited to ranges up to 2 years (selected range: %d days); use --by month or --by year instead", spanDays)
		}
	case model.StatsGranularityMonth:
		if spanDays < 2 {
			return "", fmt.Errorf("--by month requires a range of at least 2 days; use --by hour for a single day")
		}
		if spanDays > 3660 {
			return "", fmt.Errorf("--by month is limited to ranges up to 10 years (selected range: %d days); use --by year instead", spanDays)
		}
	case model.StatsGranularityYear:
		if spanYears < 2 {
			return "", fmt.Errorf("--by year requires a multi-year range; use --by month or --by week for a single year")
		}
	}

	return requested, nil
}

func buildStatsBreakdown(
	by model.StatsGranularity,
	rangeStart, rangeEnd time.Time,
	hourSlotCounts, dayCounts, weekCounts, monthCounts map[string]int,
	yearCounts map[int]int,
) (string, []model.StatsBreakdownBucket) {
	loc := rangeStart.Location()
	spanDays := calcInclusiveCalendarDays(rangeStart, rangeEnd)

	switch by {
	case model.StatsGranularityHour:
		startHour := time.Date(rangeStart.Year(), rangeStart.Month(), rangeStart.Day(), rangeStart.Hour(), 0, 0, 0, loc)
		endHour := time.Date(rangeEnd.Year(), rangeEnd.Month(), rangeEnd.Day(), rangeEnd.Hour(), 0, 0, 0, loc)
		multiDay := spanDays > 1

		var buckets []model.StatsBreakdownBucket
		for cur := startHour; !cur.After(endHour); cur = cur.Add(time.Hour) {
			label := cur.Format("15:00")
			if multiDay {
				label = cur.Format("Jan 02 15:00")
			}
			buckets = append(buckets, model.StatsBreakdownBucket{
				Label: label,
				Count: hourSlotCounts[cur.Format("2006-01-02 15")],
			})
		}
		return "Hourly Breakdown", buckets

	case model.StatsGranularityDay:
		cur := time.Date(rangeStart.Year(), rangeStart.Month(), rangeStart.Day(), 0, 0, 0, 0, loc)
		end := time.Date(rangeEnd.Year(), rangeEnd.Month(), rangeEnd.Day(), 0, 0, 0, 0, loc)

		buckets := make([]model.StatsBreakdownBucket, 0, spanDays)
		for !cur.After(end) {
			buckets = append(buckets, model.StatsBreakdownBucket{
				Label: cur.Format("Jan 02"),
				Count: dayCounts[cur.Format("2006-01-02")],
			})
			cur = cur.AddDate(0, 0, 1)
		}
		return "Daily Breakdown", buckets

	case model.StatsGranularityWeek:
		startDay := time.Date(rangeStart.Year(), rangeStart.Month(), rangeStart.Day(), 0, 0, 0, 0, loc)
		endDay := time.Date(rangeEnd.Year(), rangeEnd.Month(), rangeEnd.Day(), 0, 0, 0, 0, loc)
		// Align to Monday of the starting week
		weekdayOffset := (int(startDay.Weekday()) + 6) % 7
		curMonday := startDay.AddDate(0, 0, -weekdayOffset)

		singleYear := rangeStart.Year() == rangeEnd.Year()
		var buckets []model.StatsBreakdownBucket
		seenWeeks := make(map[string]struct{})

		for !curMonday.After(endDay) {
			isoYear, isoWeek := curMonday.ISOWeek()
			key := fmt.Sprintf("%04d-W%02d", isoYear, isoWeek)
			if _, ok := seenWeeks[key]; !ok {
				seenWeeks[key] = struct{}{}
				label := fmt.Sprintf("%04d-W%02d", isoYear, isoWeek)
				if singleYear {
					label = fmt.Sprintf("W%02d (%s)", isoWeek, curMonday.Format("Jan 02"))
				}
				buckets = append(buckets, model.StatsBreakdownBucket{
					Label: label,
					Count: weekCounts[key],
				})
			}
			curMonday = curMonday.AddDate(0, 0, 7)
		}
		return "Weekly Breakdown", buckets

	case model.StatsGranularityYear:
		var buckets []model.StatsBreakdownBucket
		for y := rangeStart.Year(); y <= rangeEnd.Year(); y++ {
			buckets = append(buckets, model.StatsBreakdownBucket{
				Label: fmt.Sprintf("%d", y),
				Count: yearCounts[y],
			})
		}
		return "Yearly Breakdown", buckets

	default: // model.StatsGranularityMonth
		startMonth := time.Date(rangeStart.Year(), rangeStart.Month(), 1, 0, 0, 0, 0, loc)
		endMonth := time.Date(rangeEnd.Year(), rangeEnd.Month(), 1, 0, 0, 0, 0, loc)
		singleYear := startMonth.Year() == endMonth.Year()

		var buckets []model.StatsBreakdownBucket
		for cur := startMonth; !cur.After(endMonth); cur = cur.AddDate(0, 1, 0) {
			label := cur.Format("2006-01")
			if singleYear {
				label = cur.Format("Jan")
			}
			buckets = append(buckets, model.StatsBreakdownBucket{
				Label: label,
				Count: monthCounts[cur.Format("2006-01")],
			})
		}
		return "Monthly Breakdown", buckets
	}
}

func (s *StatsService) loadDurationMap(ctx context.Context) map[string]int64 {
	result := make(map[string]int64)
	if s.trackRepo == nil {
		return result
	}

	known, err := s.trackRepo.FetchKnownDurations(ctx)
	if err != nil {
		return result
	}

	for rawKey, durMs := range known {
		if artist, title, ok := strings.Cut(rawKey, "\x00"); ok {
			canonicalArtist := s.resolveArtist(artist)
			key := aliasKey(canonicalArtist, s.resolveTrack(canonicalArtist, title))
			if durMs > result[key] {
				result[key] = durMs
			}
		}
	}
	return result
}

func (s *StatsService) resolveArtist(artist string) string {
	if s.alias != nil {
		return s.alias.ResolveArtistName(artist)
	}
	return strings.TrimSpace(artist)
}

func (s *StatsService) resolveTrack(artist, title string) string {
	if s.alias != nil {
		return s.alias.ResolveTrackTitle(artist, title)
	}
	return strings.TrimSpace(title)
}

func findPeak[K comparable](counts map[K]int) (K, int) {
	var bestKey K
	var bestVal int
	for k, v := range counts {
		if v > bestVal {
			bestKey, bestVal = k, v
		}
	}
	return bestKey, bestVal
}

func normalizeKey(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

func calcInclusiveCalendarDays(start, end time.Time) int {
	s := time.Date(start.Year(), start.Month(), start.Day(), 12, 0, 0, 0, start.Location())
	e := time.Date(end.Year(), end.Month(), end.Day(), 12, 0, 0, 0, end.Location())
	if e.Before(s) {
		return 1
	}
	return int(e.Sub(s).Hours()/24) + 1
}
