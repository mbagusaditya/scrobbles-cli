package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

var fullMonthNames = [13]string{
	"", "January", "February", "March", "April", "May", "June",
	"July", "August", "September", "October", "November", "December",
}

// PeriodOptions groups all standard date/period CLI flags across commands.
type PeriodOptions struct {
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

type datePrecision int

const (
	precisionDay datePrecision = iota
	precisionMonth
	precisionYear
)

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

// parseDateBuilder parses "--date <anchor>[ <+/-Nunit>]" or compact "--date <anchor><+/-Nunit>"
// with inclusive calendar boundaries.
// Supported anchors: YYYY, YYYY-MM, YYYY-MM-DD, today, yesterday.
// Supported offsets: +Nd, -Nd, +Nw, -Nw, +Nm, -Nm, +Ny, -Ny (N >= 1).
func parseDateBuilder(expr string) (fromTime, toTime time.Time, periodLabel string, err error) {
	trimmed := strings.TrimSpace(expr)
	if trimmed == "" {
		return time.Time{}, time.Time{}, "", fmt.Errorf("invalid --date format: value cannot be empty")
	}

	tokens := strings.Fields(trimmed)
	if len(tokens) == 1 {
		if anchor, offset, ok := splitCompactDateOffset(tokens[0]); ok {
			tokens = []string{anchor, offset}
		}
	}

	if len(tokens) > 2 {
		return time.Time{}, time.Time{}, "", fmt.Errorf("invalid --date format %q: expected \"YYYY[-MM[-DD]]\" or \"<anchor> <+/-N(d|w|m|y)>\"", expr)
	}

	anchorStart, anchorEnd, prec, err := parseDateAnchor(tokens[0])
	if err != nil {
		return time.Time{}, time.Time{}, "", err
	}

	if len(tokens) == 1 {
		return anchorStart, anchorEnd, formatBuilderLabel(anchorStart, anchorEnd, prec, false), nil
	}

	sign, amount, unit, err := parseDateOffset(tokens[1])
	if err != nil {
		return time.Time{}, time.Time{}, "", err
	}

	fromTime, toTime = applyInclusiveOffset(anchorStart, anchorEnd, prec, sign, amount, unit)
	return fromTime, toTime, formatBuilderLabel(fromTime, toTime, prec, true), nil
}

// splitCompactDateOffset splits compact expressions like "2026-05-05+5d", "2026-05-05-5d", or "today-3d".
func splitCompactDateOffset(s string) (anchor, offset string, ok bool) {
	// Look for '+' or '-' starting after the minimum anchor length (4 chars for YYYY).
	for i := 4; i < len(s); i++ {
		if s[i] == '+' || s[i] == '-' {
			// Skip standard YYYY-MM or YYYY-MM-DD hyphen separators at indices 4 and 7.
			if s[i] == '-' && (i == 4 || i == 7) {
				continue
			}
			return s[:i], s[i:], true
		}
	}
	return "", "", false
}

func parseDateAnchor(raw string) (start, end time.Time, prec datePrecision, err error) {
	now := time.Now().Local()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)

	switch strings.ToLower(raw) {
	case "today":
		return todayStart, todayStart.AddDate(0, 0, 1).Add(-time.Second), precisionDay, nil
	case "yesterday":
		yStart := todayStart.AddDate(0, 0, -1)
		return yStart, todayStart.Add(-time.Second), precisionDay, nil
	}

	parts := strings.Split(raw, "-")
	switch len(parts) {
	case 1:
		if len(parts[0]) != 4 {
			return time.Time{}, time.Time{}, 0, fmt.Errorf("invalid --date anchor %q: expected YYYY, YYYY-MM, YYYY-MM-DD, today, or yesterday", raw)
		}
		t, parseErr := time.ParseInLocation("2006", raw, time.Local)
		if parseErr != nil {
			return time.Time{}, time.Time{}, 0, fmt.Errorf("invalid year in --date %q: %w", raw, parseErr)
		}
		s := time.Date(t.Year(), time.January, 1, 0, 0, 0, 0, time.Local)
		return s, s.AddDate(1, 0, 0).Add(-time.Second), precisionYear, nil

	case 2:
		if len(parts[0]) != 4 || len(parts[1]) != 2 {
			return time.Time{}, time.Time{}, 0, fmt.Errorf("invalid --date anchor %q: expected YYYY-MM (e.g., 2026-05)", raw)
		}
		t, parseErr := time.ParseInLocation("2006-01", raw, time.Local)
		if parseErr != nil {
			return time.Time{}, time.Time{}, 0, fmt.Errorf("invalid year-month in --date %q: %w", raw, parseErr)
		}
		s := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.Local)
		return s, s.AddDate(0, 1, 0).Add(-time.Second), precisionMonth, nil

	case 3:
		if len(parts[0]) != 4 || len(parts[1]) != 2 || len(parts[2]) != 2 {
			return time.Time{}, time.Time{}, 0, fmt.Errorf("invalid --date anchor %q: expected YYYY-MM-DD (e.g., 2026-05-09)", raw)
		}
		t, parseErr := time.ParseInLocation("2006-01-02", raw, time.Local)
		if parseErr != nil {
			return time.Time{}, time.Time{}, 0, fmt.Errorf("invalid calendar date in --date %q: %w", raw, parseErr)
		}
		s := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
		return s, s.AddDate(0, 0, 1).Add(-time.Second), precisionDay, nil

	default:
		return time.Time{}, time.Time{}, 0, fmt.Errorf("invalid --date anchor %q: expected YYYY, YYYY-MM, YYYY-MM-DD, today, or yesterday", raw)
	}
}

func parseDateOffset(raw string) (sign int, amount int, unit byte, err error) {
	if len(raw) < 3 {
		return 0, 0, 0, fmt.Errorf("invalid --date offset %q: expected +N<unit> or -N<unit> (units: d, w, m, y)", raw)
	}

	switch raw[0] {
	case '+':
		sign = 1
	case '-':
		sign = -1
	default:
		return 0, 0, 0, fmt.Errorf("invalid --date offset %q: offset must start with '+' or '-' (e.g., +5d, -3m)", raw)
	}

	unit = raw[len(raw)-1]
	switch unit {
	case 'd', 'w', 'm', 'y':
	default:
		return 0, 0, 0, fmt.Errorf("invalid --date offset unit %q: supported units are d (days), w (weeks), m (months), y (years)", string(unit))
	}

	numStr := raw[1 : len(raw)-1]
	amount, parseErr := strconv.Atoi(numStr)
	if parseErr != nil || amount <= 0 {
		return 0, 0, 0, fmt.Errorf("invalid --date offset value %q: expected a positive integer >= 1", raw)
	}

	return sign, amount, unit, nil
}

func applyInclusiveOffset(anchorStart, anchorEnd time.Time, prec datePrecision, sign, amount int, unit byte) (time.Time, time.Time) {
	// Inclusive span is (amount - 1) units from the anchor boundary.
	span := amount - 1

	if sign > 0 {
		from := anchorStart
		var to time.Time

		switch unit {
		case 'd':
			endDayStart := time.Date(anchorEnd.Year(), anchorEnd.Month(), anchorEnd.Day(), 0, 0, 0, 0, time.Local).AddDate(0, 0, span)
			to = endDayStart.AddDate(0, 0, 1).Add(-time.Second)
		case 'w':
			endDayStart := time.Date(anchorEnd.Year(), anchorEnd.Month(), anchorEnd.Day(), 0, 0, 0, 0, time.Local).AddDate(0, 0, (amount*7)-1)
			to = endDayStart.AddDate(0, 0, 1).Add(-time.Second)
		case 'm':
			if prec == precisionMonth || prec == precisionYear {
				// Calendar month alignment: e.g. 2026-05 +3m -> 2026-05-01 to 2026-07-31.
				to = anchorStart.AddDate(0, amount, 0).Add(-time.Second)
			} else {
				// Day-level anchor: e.g. 2026-05-01 +1m -> 2026-05-01 to 2026-05-31.
				to = anchorStart.AddDate(0, amount, 0).Add(-time.Second)
			}
		case 'y':
			to = anchorStart.AddDate(amount, 0, 0).Add(-time.Second)
		}
		return from, to
	}

	// Negative offset: target becomes start (00:00:00), anchorEnd remains end (23:59:59).
	to := anchorEnd
	var from time.Time

	switch unit {
	case 'd':
		from = anchorStart.AddDate(0, 0, -span)
	case 'w':
		from = anchorStart.AddDate(0, 0, -((amount * 7) - 1))
	case 'm':
		if prec == precisionMonth || prec == precisionYear {
			// Calendar month alignment: e.g. 2026-05 -3m -> 2026-03-01 to 2026-05-31.
			from = anchorStart.AddDate(0, -span, 0)
		} else {
			// Day-level anchor: e.g. 2026-05-31 -1m -> 2026-05-01 to 2026-05-31.
			nextDay := time.Date(anchorEnd.Year(), anchorEnd.Month(), anchorEnd.Day(), 0, 0, 0, 0, time.Local).AddDate(0, 0, 1)
			from = nextDay.AddDate(0, -amount, 0)
		}
	case 'y':
		if prec == precisionYear {
			from = anchorStart.AddDate(-span, 0, 0)
		} else {
			nextDay := time.Date(anchorEnd.Year(), anchorEnd.Month(), anchorEnd.Day(), 0, 0, 0, 0, time.Local).AddDate(0, 0, 1)
			from = nextDay.AddDate(-amount, 0, 0)
		}
	}

	return from, to
}

func formatBuilderLabel(from, to time.Time, prec datePrecision, hasOffset bool) string {
	if !hasOffset {
		switch prec {
		case precisionYear:
			return fmt.Sprintf("%d (%s to %s)", from.Year(), from.Format("2006-01-02"), to.Format("2006-01-02"))
		case precisionMonth:
			return fmt.Sprintf("%s %d (%s to %s)", fullMonthNames[from.Month()], from.Year(), from.Format("2006-01-02"), to.Format("2006-01-02"))
		case precisionDay:
			return from.Format("2006-01-02")
		}
	}

	if from.Format("2006-01-02") == to.Format("2006-01-02") {
		return from.Format("2006-01-02")
	}
	return fmt.Sprintf("%s to %s", from.Format("2006-01-02"), to.Format("2006-01-02"))
}

// parsePeriodRange validates period presets (--day, --week, --month, --year,
// --yesterday, --last-week, --last-month, --last-year), the --date builder,
// and custom ranges (--from, --to), returning [fromTime, toTime] boundaries and a display label.
func parsePeriodRange(opts PeriodOptions) (fromTime, toTime time.Time, periodLabel string, err error) {
	presetFlags := []bool{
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
		return parseDateBuilder(opts.Date)
	}

	now := time.Now().Local()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	todayEnd := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 0, time.Local)

	switch {
	case opts.Day:
		return todayStart, todayEnd, fmt.Sprintf("Today (%s)", now.Format("2006-01-02")), nil
	case opts.Yesterday:
		yStart := todayStart.AddDate(0, 0, -1)
		yEnd := todayStart.Add(-time.Second)
		return yStart, yEnd, fmt.Sprintf("Yesterday (%s)", yStart.Format("2006-01-02")), nil
	case opts.Week:
		from := todayStart.AddDate(0, 0, -6)
		return from, todayEnd, fmt.Sprintf("Last 7 Days (%s to %s)", from.Format("2006-01-02"), todayEnd.Format("2006-01-02")), nil
	case opts.LastWeek:
		// Previous 7-day window ending yesterday (inclusive).
		from := todayStart.AddDate(0, 0, -7)
		to := todayStart.Add(-time.Second)
		return from, to, fmt.Sprintf("Previous 7 Days (%s to %s)", from.Format("2006-01-02"), to.Format("2006-01-02")), nil
	case opts.Month:
		from := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
		return from, todayEnd, fmt.Sprintf("This Month (%s to %s)", from.Format("2006-01-02"), todayEnd.Format("2006-01-02")), nil
	case opts.LastMonth:
		thisMonthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
		from := thisMonthStart.AddDate(0, -1, 0)
		to := thisMonthStart.Add(-time.Second)
		return from, to, fmt.Sprintf("Last Month (%s %d)", fullMonthNames[from.Month()], from.Year()), nil
	case opts.Year:
		from := time.Date(now.Year(), time.January, 1, 0, 0, 0, 0, time.Local)
		return from, todayEnd, fmt.Sprintf("This Year (%s to %s)", from.Format("2006-01-02"), todayEnd.Format("2006-01-02")), nil
	case opts.LastYear:
		from := time.Date(now.Year()-1, time.January, 1, 0, 0, 0, 0, time.Local)
		to := time.Date(now.Year(), time.January, 1, 0, 0, 0, 0, time.Local).Add(-time.Second)
		return from, to, fmt.Sprintf("Last Year (%d)", from.Year()), nil
	default:
		return parseDateRange(opts.From, opts.To)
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

// copyToClipboard copies text to the system clipboard using native OS/WSL utilities
// without requiring CGO or X11 build dependencies.
func copyToClipboard(text string) error {
	candidates := [][]string{
		// Ganti entri {"clip.exe"} di copyToClipboard dengan:
		{"powershell.exe", "-NoProfile", "-Command", "[Console]::InputEncoding = [System.Text.Encoding]::UTF8; Set-Clipboard -Value ([Console]::In.ReadToEnd())"}, // WSL 2 & Windows
		{"pbcopy"},                           // macOS
		{"wl-copy"},                          // Wayland
		{"xclip", "-selection", "clipboard"}, // X11 (xclip)
		{"xsel", "--clipboard", "--input"},   // X11 (xsel)
	}

	for _, args := range candidates {
		binPath, err := exec.LookPath(args[0])
		if err != nil {
			continue
		}

		cmd := exec.Command(binPath, args[1:]...)
		cmd.Stdin = strings.NewReader(text)
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("clipboard command %q failed: %w", args[0], err)
		}
		return nil
	}

	return fmt.Errorf("no clipboard utility found (tried clip.exe, pbcopy, wl-copy, xclip, xsel)")
}
