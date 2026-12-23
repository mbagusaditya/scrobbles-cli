package service

import (
	"context"
	"testing"
	"time"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/repository"
)

type fakeTrajectoryRepo struct {
	rows []repository.TrajectoryScrobbleRow
}

func (f *fakeTrajectoryRepo) StreamAllScrobbles(_ context.Context, fn func(repository.TrajectoryScrobbleRow) error) error {
	for _, r := range f.rows {
		if err := fn(r); err != nil {
			return err
		}
	}
	return nil
}

func TestClassifyMomentum(t *testing.T) {
	tests := []struct {
		name          string
		daysSinceLast int
		last30        int
		prev30        int
		peakRolling30 int
		resurgeGap    bool
		want          model.TrajectoryStatus
	}{
		{"dormant at 60 days", 60, 0, 5, 10, false, model.StatusDormant},
		{"peak within 90 percent of peak rolling 30", 1, 9, 5, 10, false, model.StatusPeak},
		{"resurging after gap", 2, 3, 0, 20, true, model.StatusResurging},
		{"rising from zero prev30", 2, 2, 0, 20, false, model.StatusRising},
		{"rising above 1.2x", 2, 13, 10, 30, false, model.StatusRising},
		{"steady within -20 to +20 percent", 2, 10, 10, 30, false, model.StatusSteady},
		{"steady lower boundary 0.8x", 2, 8, 10, 30, false, model.StatusSteady},
		{"cooling down below 0.8x", 2, 7, 10, 30, false, model.StatusCoolingDown},
		{"cooling down when last30 is zero but not dormant", 40, 0, 5, 10, false, model.StatusCoolingDown},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := classifyMomentum(tc.daysSinceLast, tc.last30, tc.prev30, tc.peakRolling30, tc.resurgeGap)
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPeakRolling30Count(t *testing.T) {
	base := time.Date(2026, time.May, 1, 12, 0, 0, 0, time.UTC)
	plays := []time.Time{
		base,
		base.AddDate(0, 0, 10),
		base.AddDate(0, 0, 20),
		base.AddDate(0, 0, 25),
		base.AddDate(0, 0, 90),
	}

	if got := peakRolling30Count(plays); got != 4 {
		t.Errorf("peakRolling30Count = %d, want 4", got)
	}
}

func TestComputeLongestStreak(t *testing.T) {
	loc := time.UTC
	base := time.Date(2026, time.January, 1, 10, 0, 0, 0, loc)
	plays := []time.Time{
		base,
		base.Add(2 * time.Hour), // same day, should not inflate streak
		base.AddDate(0, 0, 1),
		base.AddDate(0, 0, 3), // gap
		base.AddDate(0, 0, 4),
		base.AddDate(0, 0, 5),
	}

	gotLen, gotStart, gotEnd := computeLongestStreak(plays, loc)
	if gotLen != 3 {
		t.Fatalf("streak len = %d, want 3", gotLen)
	}
	if !gotStart.Equal(time.Date(2026, time.January, 4, 0, 0, 0, 0, loc)) {
		t.Errorf("streak start = %v, want 2026-01-04", gotStart)
	}
	if !gotEnd.Equal(time.Date(2026, time.January, 6, 0, 0, 0, 0, loc)) {
		t.Errorf("streak end = %v, want 2026-01-06", gotEnd)
	}
}

func TestBuildTimelineBuckets_MonthlyAndWeekly(t *testing.T) {
	loc := time.UTC
	plays := []time.Time{
		time.Date(2026, time.January, 10, 12, 0, 0, 0, loc),
		time.Date(2026, time.January, 20, 12, 0, 0, 0, loc),
		time.Date(2026, time.March, 5, 12, 0, 0, 0, loc),
	}

	buckets, peakLabel, peakPlays := buildTimelineBuckets(plays, model.TrajectoryByMonth, loc)
	if len(buckets) != 3 {
		t.Fatalf("expected 3 monthly buckets (Jan, Feb, Mar), got %d", len(buckets))
	}
	if buckets[1].Label != "2026-02" || buckets[1].Plays != 0 || buckets[1].Cumulative != 2 {
		t.Errorf("zero-filled Feb bucket unexpected: %+v", buckets[1])
	}
	if peakLabel != "2026-01" || peakPlays != 2 {
		t.Errorf("peak = (%q, %d), want (2026-01, 2)", peakLabel, peakPlays)
	}

	wBuckets, _, _ := buildTimelineBuckets(plays[:2], model.TrajectoryByWeek, loc)
	if len(wBuckets) < 2 {
		t.Fatalf("expected at least 2 weekly buckets, got %d", len(wBuckets))
	}
}

func TestGetTrajectory_ArtistAndTrackStates(t *testing.T) {
	now := time.Date(2026, time.December, 24, 12, 0, 0, 0, time.UTC)
	repo := &fakeTrajectoryRepo{
		rows: []repository.TrajectoryScrobbleRow{
			{RawArtist: "MyGO!!!!!", RawTitle: "迷星叫", PlayedAt: now.AddDate(0, 0, -5).Unix()},
			{RawArtist: "MyGO!!!!!", RawTitle: "迷星叫", PlayedAt: now.AddDate(0, 0, -1).Unix()},
			{RawArtist: "Ave Mujica", RawTitle: "KiLLKiSS", PlayedAt: now.AddDate(0, 0, -10).Unix()},
			// Duplicate track title across two artists for ambiguity test
			{RawArtist: "MyGO!!!!!", RawTitle: "Shared", PlayedAt: now.AddDate(0, 0, -3).Unix()},
			{RawArtist: "Ave Mujica", RawTitle: "Shared", PlayedAt: now.AddDate(0, 0, -2).Unix()},
		},
	}
	svc := NewTrajectoryService(repo, nil)

	t.Run("empty query returns error", func(t *testing.T) {
		if _, err := svc.GetTrajectory(context.Background(), model.TrajectoryFilter{Query: "   "}); err == nil {
			t.Fatal("expected error for empty query")
		}
	})

	t.Run("found artist", func(t *testing.T) {
		res, err := svc.GetTrajectory(context.Background(), model.TrajectoryFilter{
			Target: model.TrajectoryTargetArtist,
			Query:  "MyGO!!!!!",
			Now:    now,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !res.Found || res.TotalPlays != 3 || res.Status != model.StatusPeak {
			t.Errorf("unexpected result: found=%v total=%d status=%q", res.Found, res.TotalPlays, res.Status)
		}
	})

	t.Run("ambiguous track without artist hint", func(t *testing.T) {
		res, err := svc.GetTrajectory(context.Background(), model.TrajectoryFilter{
			Target: model.TrajectoryTargetTrack,
			Query:  "Shared",
			Now:    now,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Found || len(res.Ambiguous) != 2 {
			t.Errorf("expected 2 ambiguous matches, got found=%v ambiguous=%+v", res.Found, res.Ambiguous)
		}
	})

	t.Run("fuzzy suggestion when not found", func(t *testing.T) {
		res, err := svc.GetTrajectory(context.Background(), model.TrajectoryFilter{
			Target: model.TrajectoryTargetArtist,
			Query:  "MyG0!!!!!",
			Now:    now,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Found || len(res.Suggestions) == 0 || res.Suggestions[0].Name != "MyGO!!!!!" {
			t.Errorf("expected suggestion MyGO!!!!!, got found=%v suggestions=%+v", res.Found, res.Suggestions)
		}
	})
}
