package period

import (
	"testing"
	"time"
)

func TestParseDateBuilder_Anchors(t *testing.T) {
	now := time.Now().Local()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	todayEnd := todayStart.AddDate(0, 0, 1).Add(-time.Second)

	tests := []struct {
		name      string
		expr      string
		wantFrom  time.Time
		wantTo    time.Time
		wantLabel string
	}{
		{
			name:      "year anchor",
			expr:      "2026",
			wantFrom:  time.Date(2026, time.January, 1, 0, 0, 0, 0, time.Local),
			wantTo:    time.Date(2026, time.December, 31, 23, 59, 59, 0, time.Local),
			wantLabel: "2026 (2026-01-01 to 2026-12-31)",
		},
		{
			name:      "month anchor leap year feb",
			expr:      "2024-02",
			wantFrom:  time.Date(2024, time.February, 1, 0, 0, 0, 0, time.Local),
			wantTo:    time.Date(2024, time.February, 29, 23, 59, 59, 0, time.Local),
			wantLabel: "February 2024 (2024-02-01 to 2024-02-29)",
		},
		{
			name:      "day anchor",
			expr:      "2026-05-09",
			wantFrom:  time.Date(2026, time.May, 9, 0, 0, 0, 0, time.Local),
			wantTo:    time.Date(2026, time.May, 9, 23, 59, 59, 0, time.Local),
			wantLabel: "2026-05-09",
		},
		{
			name:      "today anchor",
			expr:      "TODAY",
			wantFrom:  todayStart,
			wantTo:    todayEnd,
			wantLabel: todayStart.Format("2006-01-02"),
		},
		{
			name:      "yesterday anchor",
			expr:      "yesterday",
			wantFrom:  todayStart.AddDate(0, 0, -1),
			wantTo:    todayStart.Add(-time.Second),
			wantLabel: todayStart.AddDate(0, 0, -1).Format("2006-01-02"),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotFrom, gotTo, gotLabel, err := ParseDateBuilder(tc.expr)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !gotFrom.Equal(tc.wantFrom) {
				t.Errorf("from = %v, want %v", gotFrom, tc.wantFrom)
			}
			if !gotTo.Equal(tc.wantTo) {
				t.Errorf("to = %v, want %v", gotTo, tc.wantTo)
			}
			if gotLabel != tc.wantLabel {
				t.Errorf("label = %q, want %q", gotLabel, tc.wantLabel)
			}
		})
	}
}

func TestParseDateBuilder_Offsets(t *testing.T) {
	tests := []struct {
		name      string
		expr      string
		wantFrom  time.Time
		wantTo    time.Time
		wantLabel string
	}{
		{
			name:      "compact positive days",
			expr:      "2026-05-05+5d",
			wantFrom:  time.Date(2026, time.May, 5, 0, 0, 0, 0, time.Local),
			wantTo:    time.Date(2026, time.May, 9, 23, 59, 59, 0, time.Local),
			wantLabel: "2026-05-05 to 2026-05-09",
		},
		{
			name:      "spaced negative days",
			expr:      "2026-05-05 -5d",
			wantFrom:  time.Date(2026, time.May, 1, 0, 0, 0, 0, time.Local),
			wantTo:    time.Date(2026, time.May, 5, 23, 59, 59, 0, time.Local),
			wantLabel: "2026-05-01 to 2026-05-05",
		},
		{
			name:      "single day offset collapses label",
			expr:      "2026-05-05+1d",
			wantFrom:  time.Date(2026, time.May, 5, 0, 0, 0, 0, time.Local),
			wantTo:    time.Date(2026, time.May, 5, 23, 59, 59, 0, time.Local),
			wantLabel: "2026-05-05",
		},
		{
			name:      "positive weeks",
			expr:      "2026-05-01 +2w",
			wantFrom:  time.Date(2026, time.May, 1, 0, 0, 0, 0, time.Local),
			wantTo:    time.Date(2026, time.May, 14, 23, 59, 59, 0, time.Local),
			wantLabel: "2026-05-01 to 2026-05-14",
		},
		{
			name:      "negative weeks",
			expr:      "2026-05-14-1w",
			wantFrom:  time.Date(2026, time.May, 8, 0, 0, 0, 0, time.Local),
			wantTo:    time.Date(2026, time.May, 14, 23, 59, 59, 0, time.Local),
			wantLabel: "2026-05-08 to 2026-05-14",
		},
		{
			name:      "month anchor negative months",
			expr:      "2026-05 -3m",
			wantFrom:  time.Date(2026, time.March, 1, 0, 0, 0, 0, time.Local),
			wantTo:    time.Date(2026, time.May, 31, 23, 59, 59, 0, time.Local),
			wantLabel: "2026-03-01 to 2026-05-31",
		},
		{
			name:      "year anchor positive years",
			expr:      "2024+2y",
			wantFrom:  time.Date(2024, time.January, 1, 0, 0, 0, 0, time.Local),
			wantTo:    time.Date(2025, time.December, 31, 23, 59, 59, 0, time.Local),
			wantLabel: "2024-01-01 to 2025-12-31",
		},
		{
			name:      "day anchor negative months",
			expr:      "2026-05-10 -1m",
			wantFrom:  time.Date(2026, time.April, 11, 0, 0, 0, 0, time.Local),
			wantTo:    time.Date(2026, time.May, 10, 23, 59, 59, 0, time.Local),
			wantLabel: "2026-04-11 to 2026-05-10",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotFrom, gotTo, gotLabel, err := ParseDateBuilder(tc.expr)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !gotFrom.Equal(tc.wantFrom) {
				t.Errorf("from = %v, want %v", gotFrom, tc.wantFrom)
			}
			if !gotTo.Equal(tc.wantTo) {
				t.Errorf("to = %v, want %v", gotTo, tc.wantTo)
			}
			if gotLabel != tc.wantLabel {
				t.Errorf("label = %q, want %q", gotLabel, tc.wantLabel)
			}
		})
	}
}

func TestParseDateBuilder_Errors(t *testing.T) {
	invalid := []string{
		"",
		"   ",
		"2026-05-01 +5d extra",
		"26",
		"2026-5",
		"2026-02-30",
		"2026-05-01 5d",
		"2026-05-01 +0d",
		"2026-05-01 -3x",
		"2026-05-01 +",
	}

	for _, expr := range invalid {
		t.Run(expr, func(t *testing.T) {
			if _, _, _, err := ParseDateBuilder(expr); err == nil {
				t.Errorf("expected error for %q, got nil", expr)
			}
		})
	}
}
