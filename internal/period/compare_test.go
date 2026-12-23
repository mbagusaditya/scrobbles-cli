package period

import (
	"testing"
	"time"
)

func TestPreviousRange(t *testing.T) {
	tests := []struct {
		name      string
		from      time.Time
		to        time.Time
		wantFrom  time.Time
		wantTo    time.Time
		wantLabel string
	}{
		{
			name:      "full calendar month shifts by month",
			from:      time.Date(2026, time.March, 1, 0, 0, 0, 0, time.Local),
			to:        time.Date(2026, time.March, 31, 23, 59, 59, 0, time.Local),
			wantFrom:  time.Date(2026, time.February, 1, 0, 0, 0, 0, time.Local),
			wantTo:    time.Date(2026, time.February, 28, 23, 59, 59, 0, time.Local),
			wantLabel: "Feb 2026",
		},
		{
			name:      "full calendar year shifts by year",
			from:      time.Date(2026, time.January, 1, 0, 0, 0, 0, time.Local),
			to:        time.Date(2026, time.December, 31, 23, 59, 59, 0, time.Local),
			wantFrom:  time.Date(2025, time.January, 1, 0, 0, 0, 0, time.Local),
			wantTo:    time.Date(2025, time.December, 31, 23, 59, 59, 0, time.Local),
			wantLabel: "2025",
		},
		{
			name:      "single day shifts backward by 1 day",
			from:      time.Date(2026, time.May, 10, 0, 0, 0, 0, time.Local),
			to:        time.Date(2026, time.May, 10, 23, 59, 59, 0, time.Local),
			wantFrom:  time.Date(2026, time.May, 9, 0, 0, 0, 0, time.Local),
			wantTo:    time.Date(2026, time.May, 9, 23, 59, 59, 0, time.Local),
			wantLabel: "2026-05-09",
		},
		{
			name:      "arbitrary multi-day window",
			from:      time.Date(2026, time.May, 10, 0, 0, 0, 0, time.Local),
			to:        time.Date(2026, time.May, 14, 23, 59, 59, 0, time.Local),
			wantFrom:  time.Date(2026, time.May, 5, 0, 0, 0, 0, time.Local),
			wantTo:    time.Date(2026, time.May, 9, 23, 59, 59, 0, time.Local),
			wantLabel: "2026-05-05 to 2026-05-09",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotFrom, gotTo, gotLabel, err := PreviousRange(tc.from, tc.to)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !gotFrom.Equal(tc.wantFrom) {
				t.Errorf("prevFrom = %v, want %v", gotFrom, tc.wantFrom)
			}
			if !gotTo.Equal(tc.wantTo) {
				t.Errorf("prevTo = %v, want %v", gotTo, tc.wantTo)
			}
			if gotLabel != tc.wantLabel {
				t.Errorf("label = %q, want %q", gotLabel, tc.wantLabel)
			}
		})
	}
}

func TestPreviousRange_Errors(t *testing.T) {
	now := time.Now().Local()

	if _, _, _, err := PreviousRange(time.Time{}, now); err == nil {
		t.Error("expected error for zero from time")
	}
	if _, _, _, err := PreviousRange(now, time.Time{}); err == nil {
		t.Error("expected error for zero to time")
	}
	if _, _, _, err := PreviousRange(now, now.Add(-time.Hour)); err == nil {
		t.Error("expected error when to precedes from")
	}
}
