package period

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

type precision int

const (
	precisionDay precision = iota
	precisionMonth
	precisionYear
)

// ParseDateBuilder parses "--date <anchor>[ <+/-Nunit>]" or compact "--date <anchor><+/-Nunit>"
// with inclusive calendar boundaries.
// Supported anchors: YYYY, YYYY-MM, YYYY-MM-DD, today, yesterday.
// Supported offsets: +Nd, -Nd, +Nw, -Nw, +Nm, -Nm, +Ny, -Ny (N >= 1).
func ParseDateBuilder(expr string) (from, to time.Time, label string, err error) {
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

	from, to = applyInclusiveOffset(anchorStart, anchorEnd, prec, sign, amount, unit)
	return from, to, formatBuilderLabel(from, to, prec, true), nil
}

// splitCompactDateOffset splits compact expressions like "2026-05-05+5d", "2026-05-05-5d", or "today-3d".
func splitCompactDateOffset(s string) (anchor, offset string, ok bool) {
	for i := 4; i < len(s); i++ {
		if s[i] == '+' || s[i] == '-' {
			if s[i] == '-' && (i == 4 || i == 7) {
				continue
			}
			return s[:i], s[i:], true
		}
	}
	return "", "", false
}

func parseDateAnchor(raw string) (start, end time.Time, prec precision, err error) {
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

func parseDateOffset(raw string) (sign, amount int, unit byte, err error) {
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

	amount, parseErr := strconv.Atoi(raw[1 : len(raw)-1])
	if parseErr != nil || amount <= 0 {
		return 0, 0, 0, fmt.Errorf("invalid --date offset value %q: expected a positive integer >= 1", raw)
	}

	return sign, amount, unit, nil
}

func applyInclusiveOffset(anchorStart, anchorEnd time.Time, prec precision, sign, amount int, unit byte) (time.Time, time.Time) {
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
			to = anchorStart.AddDate(0, amount, 0).Add(-time.Second)
		case 'y':
			to = anchorStart.AddDate(amount, 0, 0).Add(-time.Second)
		}
		return from, to
	}

	to := anchorEnd
	var from time.Time

	switch unit {
	case 'd':
		from = anchorStart.AddDate(0, 0, -span)
	case 'w':
		from = anchorStart.AddDate(0, 0, -((amount * 7) - 1))
	case 'm':
		if prec == precisionMonth || prec == precisionYear {
			from = anchorStart.AddDate(0, -span, 0)
		} else {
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

func formatBuilderLabel(from, to time.Time, prec precision, hasOffset bool) string {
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
