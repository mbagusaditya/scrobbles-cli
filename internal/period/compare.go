package period

import (
	"fmt"
	"time"
)

// PreviousRange computes the immediately preceding equivalent period for a bounded range.
// Calendar-aligned full months and full years shift by calendar unit; other ranges shift
// backward by their exact duration.
func PreviousRange(from, to time.Time) (prevFrom, prevTo time.Time, label string, err error) {
	if from.IsZero() || to.IsZero() {
		return time.Time{}, time.Time{}, "", fmt.Errorf("--compare requires a bounded time range (e.g., --week, --month, --year, --date, or --from/--to)")
	}
	if to.Before(from) {
		return time.Time{}, time.Time{}, "", fmt.Errorf("invalid time range: end time precedes start time")
	}

	// Full calendar month check (e.g. 2026-12-01 00:00:00 .. 2026-12-31 23:59:59)
	if isFullCalendarMonth(from, to) {
		pf := from.AddDate(0, -1, 0)
		pt := from.Add(-time.Second)
		return pf, pt, pf.Format("Jan 2006"), nil
	}

	// Full calendar year check (e.g. 2026-01-01 00:00:00 .. 2026-12-31 23:59:59)
	if isFullCalendarYear(from, to) {
		pf := from.AddDate(-1, 0, 0)
		pt := from.Add(-time.Second)
		return pf, pt, pf.Format("2006"), nil
	}

	// Duration-based equivalent window (inclusive seconds)
	dur := to.Sub(from)
	pt := from.Add(-time.Second)
	pf := pt.Add(-dur)

	if pf.Format("2006-01-02") == pt.Format("2006-01-02") {
		return pf, pt, pf.Format("2006-01-02"), nil
	}
	return pf, pt, fmt.Sprintf("%s to %s", pf.Format("2006-01-02"), pt.Format("2006-01-02")), nil
}

func isFullCalendarMonth(from, to time.Time) bool {
	if from.Day() != 1 || from.Hour() != 0 || from.Minute() != 0 || from.Second() != 0 {
		return false
	}
	lastOfMonth := from.AddDate(0, 1, -1)
	return to.Year() == lastOfMonth.Year() &&
		to.Month() == lastOfMonth.Month() &&
		to.Day() == lastOfMonth.Day()
}

func isFullCalendarYear(from, to time.Time) bool {
	if from.Month() != time.January || from.Day() != 1 || from.Hour() != 0 || from.Minute() != 0 || from.Second() != 0 {
		return false
	}
	return to.Year() == from.Year() &&
		to.Month() == time.December &&
		to.Day() == 31
}
