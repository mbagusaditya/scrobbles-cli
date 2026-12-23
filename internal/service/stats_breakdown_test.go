package service

import (
	"testing"
	"time"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
)

func TestClassifyDaypart(t *testing.T) {
	tests := []struct {
		hour int
		want int
	}{
		{5, 0}, {11, 0}, // Morning
		{12, 1}, {17, 1}, // Afternoon
		{18, 2}, {20, 2}, // Evening
		{21, 3}, {0, 3}, {4, 3}, // Night
	}
	for _, tc := range tests {
		if got := classifyDaypart(tc.hour); got != tc.want {
			t.Errorf("classifyDaypart(%d) = %d, want %d", tc.hour, got, tc.want)
		}
	}
}

func TestIsBetterSession(t *testing.T) {
	s1 := model.StatsSessionHighlight{Plays: 5, DurationMs: 1000}
	s2 := model.StatsSessionHighlight{Plays: 4, DurationMs: 9999}
	s3 := model.StatsSessionHighlight{Plays: 5, DurationMs: 2000}

	if !isBetterSession(s1, s2) {
		t.Error("expected more plays to win")
	}
	if !isBetterSession(s3, s1) {
		t.Error("expected longer duration to break play tie")
	}
	if isBetterSession(s1, s3) {
		t.Error("expected shorter duration to lose play tie")
	}
}

func TestResolveStatsGranularity(t *testing.T) {
	base := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.Local)

	t.Run("auto selection", func(t *testing.T) {
		tests := []struct {
			name string
			end  time.Time
			want model.StatsGranularity
		}{
			{"1 day -> hour", base, model.StatsGranularityHour},
			{"30 days -> day", base.AddDate(0, 0, 29), model.StatsGranularityDay},
			{"365 days -> month", base.AddDate(0, 0, 364), model.StatsGranularityMonth},
			{"5 years -> year", base.AddDate(5, 0, 0), model.StatsGranularityYear},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				got, err := resolveStatsGranularity(model.StatsGranularityAuto, base, tc.end)
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if got != tc.want {
					t.Errorf("got %q, want %q", got, tc.want)
				}
			})
		}
	})

	t.Run("explicit validation errors", func(t *testing.T) {
		cases := []struct {
			name string
			req  model.StatsGranularity
			end  time.Time
		}{
			{"hour > 3 days", model.StatsGranularityHour, base.AddDate(0, 0, 3)},
			{"day < 2 days", model.StatsGranularityDay, base},
			{"day > 62 days", model.StatsGranularityDay, base.AddDate(0, 0, 62)},
			{"week < 7 days", model.StatsGranularityWeek, base.AddDate(0, 0, 5)},
			{"month < 2 days", model.StatsGranularityMonth, base},
			{"year single year", model.StatsGranularityYear, base.AddDate(0, 6, 0)},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := resolveStatsGranularity(tc.req, base, tc.end); err == nil {
					t.Errorf("expected error for %s, got nil", tc.name)
				}
			})
		}
	})
}

func TestBuildStatsBreakdown_AllGranularities(t *testing.T) {
	loc := time.Local
	start := time.Date(2026, time.January, 1, 0, 0, 0, 0, loc)
	end := time.Date(2026, time.January, 3, 23, 0, 0, 0, loc)

	t.Run("day", func(t *testing.T) {
		title, buckets := buildStatsBreakdown(model.StatsGranularityDay, start, end, nil, map[int]int{20260102: 7}, nil, nil, nil)
		if title != "Daily Breakdown" || len(buckets) != 3 || buckets[1].Count != 7 {
			t.Errorf("unexpected daily breakdown: %q %+v", title, buckets)
		}
	})

	t.Run("month single year", func(t *testing.T) {
		mEnd := time.Date(2026, time.March, 1, 0, 0, 0, 0, loc)
		title, buckets := buildStatsBreakdown(model.StatsGranularityMonth, start, mEnd, nil, nil, nil, map[int]int{202602: 12}, nil)
		if title != "Monthly Breakdown" || len(buckets) != 3 || buckets[1].Label != "Feb" || buckets[1].Count != 12 {
			t.Errorf("unexpected monthly breakdown: %q %+v", title, buckets)
		}
	})

	t.Run("year", func(t *testing.T) {
		yEnd := time.Date(2027, time.December, 31, 0, 0, 0, 0, loc)
		title, buckets := buildStatsBreakdown(model.StatsGranularityYear, start, yEnd, nil, nil, nil, nil, map[int]int{2026: 100, 2027: 50})
		if title != "Yearly Breakdown" || len(buckets) != 2 || buckets[0].Label != "2026" || buckets[0].Count != 100 {
			t.Errorf("unexpected yearly breakdown: %q %+v", title, buckets)
		}
	})
}

func TestCalcInclusiveCalendarDays(t *testing.T) {
	loc := time.Local
	d1 := time.Date(2026, time.May, 1, 23, 59, 0, 0, loc)
	d2 := time.Date(2026, time.May, 3, 0, 1, 0, 0, loc)

	if got := calcInclusiveCalendarDays(d1, d2); got != 3 {
		t.Errorf("got %d, want 3", got)
	}
	if got := calcInclusiveCalendarDays(d2, d1); got != 1 {
		t.Errorf("reversed range should clamp to 1, got %d", got)
	}
}
