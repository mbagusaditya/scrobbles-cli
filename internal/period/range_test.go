package period

import (
	"testing"
	"time"
)

func TestParseCalendar(t *testing.T) {
	now := time.Now().Local()

	t.Run("default current year", func(t *testing.T) {
		from, to, label, isMonthly, err := ParseCalendar(0, 0)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if isMonthly {
			t.Error("expected isMonthly = false")
		}
		if from.Year() != now.Year() || to.Year() != now.Year() {
			t.Errorf("expected year %d, got %d..%d", now.Year(), from.Year(), to.Year())
		}
		if label == "" {
			t.Error("expected non-empty label")
		}
	})

	t.Run("leap year february", func(t *testing.T) {
		from, to, label, isMonthly, err := ParseCalendar(2024, 2)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !isMonthly {
			t.Error("expected isMonthly = true")
		}
		if from.Day() != 1 || to.Day() != 29 {
			t.Errorf("expected Feb 1..29, got %v..%v", from, to)
		}
		if label != "February 2024" {
			t.Errorf("label = %q, want %q", label, "February 2024")
		}
	})

	t.Run("invalid bounds", func(t *testing.T) {
		if _, _, _, _, err := ParseCalendar(1999, 1); err == nil {
			t.Error("expected error for year < 2000")
		}
		if _, _, _, _, err := ParseCalendar(2026, 13); err == nil {
			t.Error("expected error for month > 12")
		}
	})
}

func TestParseDateRange(t *testing.T) {
	t.Run("all time", func(t *testing.T) {
		from, to, label, err := ParseDateRange("", "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !from.IsZero() || !to.IsZero() || label != "All Time" {
			t.Errorf("unexpected result: from=%v to=%v label=%q", from, to, label)
		}
	})

	t.Run("from only", func(t *testing.T) {
		from, to, label, err := ParseDateRange("2026-01-10", "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if from.IsZero() || !to.IsZero() || label != "Since 2026-01-10" {
			t.Errorf("unexpected result: from=%v to=%v label=%q", from, to, label)
		}
	})

	t.Run("to only", func(t *testing.T) {
		from, to, label, err := ParseDateRange("", "2026-01-20")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !from.IsZero() || to.IsZero() || label != "Until 2026-01-20" {
			t.Errorf("unexpected result: from=%v to=%v label=%q", from, to, label)
		}
	})

	t.Run("reversed range error", func(t *testing.T) {
		if _, _, _, err := ParseDateRange("2026-05-10", "2026-05-01"); err == nil {
			t.Error("expected error when --from is after --to")
		}
	})
}

func TestParseRange_Validation(t *testing.T) {
	if _, _, _, err := ParseRange(Options{Day: true, Week: true}); err == nil {
		t.Error("expected error when multiple presets are active")
	}
	if _, _, _, err := ParseRange(Options{Month: true, Date: "2026-05"}); err == nil {
		t.Error("expected error when preset and --date are combined")
	}
	if _, _, _, err := ParseRange(Options{Date: "2026-05", From: "2026-05-01"}); err == nil {
		t.Error("expected error when --date and --from are combined")
	}
}
