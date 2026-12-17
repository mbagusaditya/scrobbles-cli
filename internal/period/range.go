package period

import (
	"fmt"
	"strings"
	"time"
)

var fullMonthNames = [13]string{
	"", "January", "February", "March", "April", "May", "June",
	"July", "August", "September", "October", "November", "December",
}

// Options groups all standard date/period CLI flags across commands.
type Options struct {
	Date      string
	From      string
	To        string
	Day       bool
	Week      bool
	Month     bool
	Year      bool
	Yesterday bool
	LastWeek  bool
	LastMonth bool
	LastYear  bool
}

// ParseCalendar converts year and month integers into a full calendar time range.
// - year == 0 -> defaults to the current year.
// - month == 0 -> full year (Jan 1 00:00:00 to Dec 31 23:59:59).
// - month 1..12 -> full calendar month in that year (handles leap years).
func ParseCalendar(year, month int) (from, to time.Time, label string, isMonthly bool, err error) {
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

// ParseDateRange parses YYYY-MM-DD date strings into local time boundaries
// (00:00:00 for from, 23:59:59 for to), validates their order, and returns a period label.
func ParseDateRange(fromStr, toStr string) (from, to time.Time, label string, err error) {
	label = "All Time"

	if fromStr != "" {
		t, parseErr := time.ParseInLocation("2006-01-02", fromStr, time.Local)
		if parseErr != nil {
			return time.Time{}, time.Time{}, "", fmt.Errorf("invalid --from date format (expected YYYY-MM-DD): %w", parseErr)
		}
		from = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
	}

	if toStr != "" {
		t, parseErr := time.ParseInLocation("2006-01-02", toStr, time.Local)
		if parseErr != nil {
			return time.Time{}, time.Time{}, "", fmt.Errorf("invalid --to date format (expected YYYY-MM-DD): %w", parseErr)
		}
		to = time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 0, time.Local)
	}

	if !from.IsZero() && !to.IsZero() {
		if from.After(to) {
			return time.Time{}, time.Time{}, "", fmt.Errorf("invalid date range: --from cannot be later than --to")
		}
		label = fmt.Sprintf("%s to %s", from.Format("2006-01-02"), to.Format("2006-01-02"))
	} else if !from.IsZero() {
		label = fmt.Sprintf("Since %s", from.Format("2006-01-02"))
	} else if !to.IsZero() {
		label = fmt.Sprintf("Until %s", to.Format("2006-01-02"))
	}

	return from, to, label, nil
}

// ParseRange validates period presets, the --date builder, and --from/--to ranges,
// returning local [from, to] boundaries and a display label.
func ParseRange(opts Options) (from, to time.Time, label string, err error) {
	presetFlags := [8]bool{
		opts.Day, opts.Week, opts.Month, opts.Year,
		opts.Yesterday, opts.LastWeek, opts.LastMonth, opts.LastYear,
	}

	presetCount := 0
	for _, active := range presetFlags {
		if active {
			presetCount++
		}
	}

	hasDate := strings.TrimSpace(opts.Date) != ""
	hasFromTo := opts.From != "" || opts.To != ""

	modeCount := 0
	if presetCount > 0 {
		modeCount++
	}
	if hasDate {
		modeCount++
	}
	if hasFromTo {
		modeCount++
	}

	if presetCount > 1 {
		return time.Time{}, time.Time{}, "", fmt.Errorf("select only one period preset (--day, --week, --month, --year, --yesterday, --last-week, --last-month, or --last-year)")
	}
	if modeCount > 1 {
		return time.Time{}, time.Time{}, "", fmt.Errorf("cannot combine period presets, --date, and --from/--to flags together")
	}

	if hasDate {
		return ParseDateBuilder(opts.Date)
	}

	now := time.Now().Local()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	todayEnd := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 0, time.Local)

	switch {
	case opts.Day:
		return todayStart, todayEnd, fmt.Sprintf("Today (%s)", now.Format("2006-01-02")), nil
	case opts.Yesterday:
		yStart := todayStart.AddDate(0, 0, -1)
		return yStart, todayStart.Add(-time.Second), fmt.Sprintf("Yesterday (%s)", yStart.Format("2006-01-02")), nil
	case opts.Week:
		start := todayStart.AddDate(0, 0, -6)
		return start, todayEnd, fmt.Sprintf("Last 7 Days (%s to %s)", start.Format("2006-01-02"), todayEnd.Format("2006-01-02")), nil
	case opts.LastWeek:
		start := todayStart.AddDate(0, 0, -7)
		end := todayStart.Add(-time.Second)
		return start, end, fmt.Sprintf("Previous 7 Days (%s to %s)", start.Format("2006-01-02"), end.Format("2006-01-02")), nil
	case opts.Month:
		start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
		return start, todayEnd, fmt.Sprintf("This Month (%s to %s)", start.Format("2006-01-02"), todayEnd.Format("2006-01-02")), nil
	case opts.LastMonth:
		thisMonthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
		start := thisMonthStart.AddDate(0, -1, 0)
		return start, thisMonthStart.Add(-time.Second), fmt.Sprintf("Last Month (%s %d)", fullMonthNames[start.Month()], start.Year()), nil
	case opts.Year:
		start := time.Date(now.Year(), time.January, 1, 0, 0, 0, 0, time.Local)
		return start, todayEnd, fmt.Sprintf("This Year (%s to %s)", start.Format("2006-01-02"), todayEnd.Format("2006-01-02")), nil
	case opts.LastYear:
		start := time.Date(now.Year()-1, time.January, 1, 0, 0, 0, 0, time.Local)
		end := time.Date(now.Year(), time.January, 1, 0, 0, 0, 0, time.Local).Add(-time.Second)
		return start, end, fmt.Sprintf("Last Year (%d)", start.Year()), nil
	default:
		return ParseDateRange(opts.From, opts.To)
	}
}
