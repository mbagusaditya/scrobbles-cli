package service

import (
	"fmt"
	"strings"
	"time"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
)

type statsAggregator struct {
	artistCounts map[string]int
	artistNames  map[string]string
	albumSet     map[string]struct{}
	trackCounts  map[string]int
	trackMeta    map[string][2]string // [0]=title, [1]=artist

	hourSlotCounts map[int]int // YYYYMMDDHH
	dayCounts      map[int]int // YYYYMMDD
	weekCounts     map[int]int // ISOYear*100 + ISOWeek
	monthCounts    map[int]int // YYYYMM
	yearCounts     map[int]int

	hourOfDayCounts [24]int
	weekdayCounts   [7]int // 0=Mon .. 6=Sun
	daypartCounts   [4]int // 0=Morning, 1=Afternoon, 2=Evening, 3=Night

	totalScrobbles      int
	actualDurationCount int
	totalDurationMs     int64
	firstPlayed         time.Time
	lastPlayed          time.Time

	curSession  model.StatsSessionHighlight
	bestSession model.StatsSessionHighlight
}

func newStatsAggregator() *statsAggregator {
	return &statsAggregator{
		artistCounts:   make(map[string]int),
		artistNames:    make(map[string]string),
		albumSet:       make(map[string]struct{}),
		trackCounts:    make(map[string]int),
		trackMeta:      make(map[string][2]string),
		hourSlotCounts: make(map[int]int),
		dayCounts:      make(map[int]int),
		weekCounts:     make(map[int]int),
		monthCounts:    make(map[int]int),
		yearCounts:     make(map[int]int),
	}
}

func (a *statsAggregator) add(playedAt int64, canonicalArtist, canonicalTitle, rawAlbum string, durationMap map[string]int64) {
	t := time.Unix(playedAt, 0).Local()
	if a.totalScrobbles == 0 {
		a.firstPlayed = t
	}
	a.lastPlayed = t
	a.totalScrobbles++

	normArtist := normalizeKey(canonicalArtist)
	normAlbum := normalizeKey(rawAlbum)
	normTitle := normalizeKey(canonicalTitle)
	trackKey := normArtist + "\x00" + normTitle

	trackDurMs := fallbackTrackDurationMs
	if durMs, ok := durationMap[trackKey]; ok && durMs > 0 {
		trackDurMs = durMs
		a.actualDurationCount++
	}
	a.totalDurationMs += trackDurMs

	if normArtist != "" {
		a.artistCounts[normArtist]++
		if _, exists := a.artistNames[normArtist]; !exists {
			a.artistNames[normArtist] = canonicalArtist
		}
	}
	if normAlbum != "" {
		a.albumSet[normArtist+"\x00"+normAlbum] = struct{}{}
	}
	if normTitle != "" {
		a.trackCounts[trackKey]++
		if _, exists := a.trackMeta[trackKey]; !exists {
			a.trackMeta[trackKey] = [2]string{canonicalTitle, canonicalArtist}
		}
	}

	a.trackSession(t, trackDurMs)

	y, m, d := t.Date()
	hr := t.Hour()
	dayKey := makeDayKey(y, int(m), d)
	a.dayCounts[dayKey]++
	a.hourSlotCounts[dayKey*100+hr]++
	a.monthCounts[y*100+int(m)]++
	a.yearCounts[y]++

	isoYear, isoWeek := t.ISOWeek()
	a.weekCounts[isoYear*100+isoWeek]++

	a.hourOfDayCounts[hr]++
	a.daypartCounts[classifyDaypart(hr)]++
	a.weekdayCounts[(int(t.Weekday())+6)%7]++
}

func (a *statsAggregator) trackSession(t time.Time, trackDurMs int64) {
	trackEnd := t.Add(time.Duration(trackDurMs) * time.Millisecond)
	if a.curSession.Plays == 0 {
		a.curSession = model.StatsSessionHighlight{
			Plays:      1,
			DurationMs: trackDurMs,
			Start:      t,
			End:        trackEnd,
		}
		return
	}

	if t.Sub(a.curSession.End) <= sessionMaxIdleGap {
		a.curSession.Plays++
		a.curSession.DurationMs += trackDurMs
		if trackEnd.After(a.curSession.End) {
			a.curSession.End = trackEnd
		}
		return
	}

	if isBetterSession(a.curSession, a.bestSession) {
		a.bestSession = a.curSession
	}
	a.curSession = model.StatsSessionHighlight{
		Plays:      1,
		DurationMs: trackDurMs,
		Start:      t,
		End:        trackEnd,
	}
}

func (a *statsAggregator) finalize(resolvedBy model.StatsGranularity, rangeStart, rangeEnd time.Time) *model.StatsResult {
	if isBetterSession(a.curSession, a.bestSession) {
		a.bestSession = a.curSession
	}

	activeDays := len(a.dayCounts)
	activeHours := len(a.hourSlotCounts)
	totalDays := max(calcInclusiveCalendarDays(rangeStart, rangeEnd), activeDays)

	peakDayKey, peakDayHits := findPeak(a.dayCounts)
	peakHour := findPeakHour(a.hourOfDayCounts)

	var repeatRatio float64
	if len(a.trackCounts) > 0 {
		repeatRatio = float64(a.totalScrobbles) / float64(len(a.trackCounts))
	}

	topArtist := buildTopHighlight(a.artistCounts, a.totalScrobbles,
		func(k string) string { return a.artistNames[k] },
		func(string) string { return "" },
	)
	topTrack := buildTopHighlight(a.trackCounts, a.totalScrobbles,
		func(k string) string { return a.trackMeta[k][0] },
		func(k string) string { return a.trackMeta[k][1] },
	)

	dayparts := []model.StatsBreakdownBucket{
		{Label: "Morning (05-11)", Count: a.daypartCounts[0]},
		{Label: "Afternoon (12-17)", Count: a.daypartCounts[1]},
		{Label: "Evening (18-20)", Count: a.daypartCounts[2]},
		{Label: "Night (21-04)", Count: a.daypartCounts[3]},
	}

	var dayOfWeek []model.StatsBreakdownBucket
	if totalDays > 1 {
		weekdayLabels := [7]string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}
		dayOfWeek = make([]model.StatsBreakdownBucket, 7)
		for i, lbl := range weekdayLabels {
			dayOfWeek[i] = model.StatsBreakdownBucket{Label: lbl, Count: a.weekdayCounts[i]}
		}
	}

	breakdownTitle, breakdown := buildStatsBreakdown(
		resolvedBy,
		rangeStart,
		rangeEnd,
		a.hourSlotCounts,
		a.dayCounts,
		a.weekCounts,
		a.monthCounts,
		a.yearCounts,
	)

	return &model.StatsResult{
		TotalScrobbles:      a.totalScrobbles,
		TotalArtists:        len(a.artistCounts),
		TotalAlbums:         len(a.albumSet),
		TotalTracks:         len(a.trackCounts),
		TotalDurationMs:     a.totalDurationMs,
		ActualDurationCount: a.actualDurationCount,
		ActualDurationRatio: (float64(a.actualDurationCount) / float64(a.totalScrobbles)) * 100.0,
		TopArtist:           topArtist,
		TopTrack:            topTrack,
		FirstScrobble:       a.firstPlayed,
		LastScrobble:        a.lastPlayed,
		ActiveHours:         activeHours,
		ActiveDays:          activeDays,
		TotalDays:           totalDays,
		AvgPerDay:           float64(a.totalScrobbles) / float64(activeDays),
		PeakDayDate:         formatDayKey(peakDayKey),
		PeakDayHits:         peakDayHits,
		PeakHour:            peakHour,
		RepeatRatio:         repeatRatio,
		LongestSession:      a.bestSession,
		Dayparts:            dayparts,
		DayOfWeek:           dayOfWeek,
		BreakdownTitle:      breakdownTitle,
		Breakdown:           breakdown,
	}
}

func buildTopHighlight(counts map[string]int, total int, nameFn, detailFn func(string) string) model.StatsShareHighlight {
	var bestKey string
	var bestVal int
	for k, v := range counts {
		if v > bestVal || (v == bestVal && v > 0 && strings.ToLower(nameFn(k)) < strings.ToLower(nameFn(bestKey))) {
			bestKey, bestVal = k, v
		}
	}
	if bestVal == 0 {
		return model.StatsShareHighlight{}
	}
	return model.StatsShareHighlight{
		Name:     nameFn(bestKey),
		Detail:   detailFn(bestKey),
		Count:    bestVal,
		SharePct: (float64(bestVal) / float64(total)) * 100.0,
	}
}

func findPeakHour(counts [24]int) int {
	var bestHour, bestVal int
	for h, v := range counts {
		if v > bestVal {
			bestHour, bestVal = h, v
		}
	}
	return bestHour
}

func makeDayKey(year, month, day int) int {
	return year*10_000 + month*100 + day
}

func formatDayKey(key int) string {
	if key == 0 {
		return ""
	}
	y := key / 10_000
	m := (key / 100) % 100
	d := key % 100
	return fmt.Sprintf("%04d-%02d-%02d", y, m, d)
}
