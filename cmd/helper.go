package cmd

import (
	"fmt"
	"os"
	"time"
)

var fullMonthNames = [13]string{
	"", "January", "February", "March", "April", "May", "June",
	"July", "August", "September", "October", "November", "December",
}

// parseCalendarPeriod converts --year and --month integers into a full calendar time range.
// - year == 0 -> defaults to the current year.
// - month == 0 -> full year (Jan 1 00:00:00 to Dec 31 23:59:59).
// - month 1..12 -> full calendar month in that year (automatically handles leap years).
func parseCalendarPeriod(year, month int) (from time.Time, to time.Time, label string, isMonthly bool, err error) {
	now := time.Now().Local()

	if year == 0 {
		year = now.Year()
	} else if year < 2000 || year > now.Year()+1 {
		return time.Time{}, time.Time{}, "", false, fmt.Errorf("invalid year (%d): enter a year between 2000 and %d", year, now.Year()+1)
	}

	if month < 0 || month > 12 {
		return time.Time{}, time.Time{}, "", false, fmt.Errorf("invalid month (%d): enter a value between 1 and 12 (e.g., --month 01)", month)
	}

	if month == 0 {
		start := time.Date(year, time.January, 1, 0, 0, 0, 0, time.Local)
		end := start.AddDate(1, 0, 0).Add(-time.Second)
		return start, end, fmt.Sprintf("%d", year), false, nil
	}

	start := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.Local)
	end := start.AddDate(0, 1, 0).Add(-time.Second)
	return start, end, fmt.Sprintf("%s %d", fullMonthNames[month], year), true, nil
}

// parseDateRange parses YYYY-MM-DD date strings into local time boundaries
// (00:00:00 for from, 23:59:59 for to), validates their order, and returns a period label.
func parseDateRange(fromStr, toStr string) (fromTime, toTime time.Time, periodLabel string, err error) {
	periodLabel = "All Time"

	if fromStr != "" {
		t, parseErr := time.ParseInLocation("2006-01-02", fromStr, time.Local)
		if parseErr != nil {
			return time.Time{}, time.Time{}, "", fmt.Errorf("invalid --from date format (expected YYYY-MM-DD): %w", parseErr)
		}
		fromTime = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
	}

	if toStr != "" {
		t, parseErr := time.ParseInLocation("2006-01-02", toStr, time.Local)
		if parseErr != nil {
			return time.Time{}, time.Time{}, "", fmt.Errorf("invalid --to date format (expected YYYY-MM-DD): %w", parseErr)
		}
		toTime = time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 0, time.Local)
	}

	if !fromTime.IsZero() && !toTime.IsZero() {
		if fromTime.After(toTime) {
			return time.Time{}, time.Time{}, "", fmt.Errorf("invalid date range: --from cannot be later than --to")
		}
		periodLabel = fmt.Sprintf("%s to %s", fromTime.Format("2006-01-02"), toTime.Format("2006-01-02"))
	} else if !fromTime.IsZero() {
		periodLabel = fmt.Sprintf("Since %s", fromTime.Format("2006-01-02"))
	} else if !toTime.IsZero() {
		periodLabel = fmt.Sprintf("Until %s", toTime.Format("2006-01-02"))
	}

	return fromTime, toTime, periodLabel, nil
}

// parsePeriodRange validates period presets (--day, --week, --month, --year) alongside
// custom ranges (--from, --to), returning [fromTime, toTime] boundaries and a display label.
func parsePeriodRange(fromStr, toStr string, day, week, month, year bool) (fromTime, toTime time.Time, periodLabel string, err error) {
	presetCount := 0
	for _, active := range []bool{day, week, month, year} {
		if active {
			presetCount++
		}
	}

	if presetCount > 1 {
		return time.Time{}, time.Time{}, "", fmt.Errorf("select only one period preset: --day, --week, --month, or --year")
	}
	if presetCount == 1 && (fromStr != "" || toStr != "") {
		return time.Time{}, time.Time{}, "", fmt.Errorf("period presets (--day/--week/--month/--year) cannot be combined with --from or --to")
	}

	now := time.Now()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	todayEnd := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 0, time.Local)

	switch {
	case day:
		return todayStart, todayEnd, fmt.Sprintf("Today (%s)", now.Format("2006-01-02")), nil
	case week:
		from := todayStart.AddDate(0, 0, -6)
		return from, todayEnd, fmt.Sprintf("Last 7 Days (%s to %s)", from.Format("2006-01-02"), todayEnd.Format("2006-01-02")), nil
	case month:
		from := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
		return from, todayEnd, fmt.Sprintf("This Month (%s to %s)", from.Format("2006-01-02"), todayEnd.Format("2006-01-02")), nil
	case year:
		from := time.Date(now.Year(), time.January, 1, 0, 0, 0, 0, time.Local)
		return from, todayEnd, fmt.Sprintf("This Year (%s to %s)", from.Format("2006-01-02"), todayEnd.Format("2006-01-02")), nil
	default:
		return parseDateRange(fromStr, toStr)
	}
}

// normalizeLimit clamps limit within [1, maxLimit], falling back to defaultLimit if <= 0.
func normalizeLimit(limit, defaultLimit, maxLimit int) int {
	if limit > maxLimit {
		fmt.Fprintf(os.Stderr, "⚠️  Limit exceeds maximum, automatically clamped to %d.\n", maxLimit)
		return maxLimit
	}
	if limit <= 0 {
		return defaultLimit
	}
	return limit
}

// normalizePagination clamps limit and page within valid bounds.
func normalizePagination(limit, page, defaultLimit, maxLimit int) (int, int) {
	limit = normalizeLimit(limit, defaultLimit, maxLimit)
	if page <= 0 {
		page = 1
	}
	return limit, page
}
