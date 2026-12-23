package service

import (
	"testing"
	"time"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
)

func TestStatsAggregator_AddAndFinalize(t *testing.T) {
	agg := newStatsAggregator()
	base := time.Date(2026, time.December, 20, 10, 0, 0, 0, time.Local)

	durationMap := map[string]int64{
		"mygo!!!!!\x00迷星叫": 240_000, // 4 min
	}

	// Session 1: 3 plays within idle gap (2 at day 1 morning, 1 slightly later)
	agg.add(base.Unix(), "MyGO!!!!!", "迷星叫", "迷跡波", durationMap)
	agg.add(base.Add(5*time.Minute).Unix(), "MyGO!!!!!", "迷星叫", "迷跡波", durationMap)
	agg.add(base.Add(10*time.Minute).Unix(), "Ave Mujica", "KiLLKiSS", "Alea jacta est", durationMap)

	// Session 2: next day night (1 play)
	nextDay := base.AddDate(0, 0, 1).Add(12 * time.Hour) // 22:00 next day
	agg.add(nextDay.Unix(), "Ave Mujica", "KiLLKiSS", "Alea jacta est", durationMap)

	res := agg.finalize(model.StatsGranularityDay, base, nextDay)

	if res.TotalScrobbles != 4 {
		t.Errorf("TotalScrobbles = %d, want 4", res.TotalScrobbles)
	}
	if res.TotalArtists != 2 {
		t.Errorf("TotalArtists = %d, want 2", res.TotalArtists)
	}
	if res.TotalAlbums != 2 {
		t.Errorf("TotalAlbums = %d, want 2", res.TotalAlbums)
	}
	if res.TotalTracks != 2 {
		t.Errorf("TotalTracks = %d, want 2", res.TotalTracks)
	}
	if res.ActualDurationCount != 2 {
		t.Errorf("ActualDurationCount = %d, want 2", res.ActualDurationCount)
	}
	if res.ActualDurationRatio != 50.0 {
		t.Errorf("ActualDurationRatio = %.1f, want 50.0", res.ActualDurationRatio)
	}
	if res.ActiveDays != 2 || res.TotalDays != 2 {
		t.Errorf("ActiveDays/TotalDays = %d/%d, want 2/2", res.ActiveDays, res.TotalDays)
	}
	if res.AvgPerDay != 2.0 {
		t.Errorf("AvgPerDay = %.1f, want 2.0", res.AvgPerDay)
	}
	if res.RepeatRatio != 2.0 {
		t.Errorf("RepeatRatio = %.1f, want 2.0", res.RepeatRatio)
	}
	// Tie-breaking (2 vs 2): alphabetical -> "Ave Mujica" < "MyGO!!!!!"
	if res.TopArtist.Name != "Ave Mujica" || res.TopArtist.Count != 2 {
		t.Errorf("TopArtist = %+v, want Ave Mujica (2)", res.TopArtist)
	}
	if res.LongestSession.Plays != 3 {
		t.Errorf("LongestSession.Plays = %d, want 3", res.LongestSession.Plays)
	}
	if res.PeakDayDate != "2026-12-20" || res.PeakDayHits != 3 {
		t.Errorf("PeakDay = %s (%d), want 2026-12-20 (3)", res.PeakDayDate, res.PeakDayHits)
	}
	if res.PeakHour != 10 {
		t.Errorf("PeakHour = %d, want 10", res.PeakHour)
	}
	if len(res.DayOfWeek) != 7 {
		t.Errorf("expected 7 DayOfWeek buckets for multi-day range, got %d", len(res.DayOfWeek))
	}
	if res.Dayparts[0].Count != 3 || res.Dayparts[3].Count != 1 {
		t.Errorf("unexpected dayparts: %+v", res.Dayparts)
	}
	if res.BreakdownTitle != "Daily Breakdown" || len(res.Breakdown) != 2 {
		t.Errorf("unexpected breakdown: %q len=%d", res.BreakdownTitle, len(res.Breakdown))
	}
}

func TestStatsAggregator_SingleDayOmitsDayOfWeek(t *testing.T) {
	agg := newStatsAggregator()
	day := time.Date(2026, time.December, 24, 15, 0, 0, 0, time.Local)
	agg.add(day.Unix(), "MyGO!!!!!", "迷星叫", "迷跡波", nil)

	res := agg.finalize(model.StatsGranularityHour, day, day)
	if len(res.DayOfWeek) != 0 {
		t.Errorf("expected empty DayOfWeek for single-day range, got %d", len(res.DayOfWeek))
	}
}

func TestDayKeyHelpers(t *testing.T) {
	if got := makeDayKey(2026, 5, 9); got != 20260509 {
		t.Errorf("makeDayKey = %d, want 20260509", got)
	}
	if got := formatDayKey(20260509); got != "2026-05-09" {
		t.Errorf("formatDayKey = %q, want 2026-05-09", got)
	}
	if got := formatDayKey(0); got != "" {
		t.Errorf("formatDayKey(0) = %q, want empty", got)
	}
}
