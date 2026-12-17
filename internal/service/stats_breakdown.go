package service

import (
	"fmt"
	"strings"
	"time"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
)

func classifyDaypart(hour int) int {
	switch {
	case hour >= 5 && hour <= 11:
		return 0 // Morning
	case hour >= 12 && hour <= 17:
		return 1 // Afternoon
	case hour >= 18 && hour <= 20:
		return 2 // Evening
	default:
		return 3 // Night (21:00 - 04:59)
	}
}

func isBetterSession(candidate, current model.StatsSessionHighlight) bool {
	if candidate.Plays != current.Plays {
		return candidate.Plays > current.Plays
	}
	return candidate.DurationMs > current.DurationMs
}

func resolveStatsGranularity(requested model.StatsGranularity, rangeStart, rangeEnd time.Time) (model.StatsGranularity, error) {
	spanDays := calcInclusiveCalendarDays(rangeStart, rangeEnd)
	spanYears := rangeEnd.Year() - rangeStart.Year() + 1

	if requested == model.StatsGranularityAuto {
		switch {
		case spanDays <= 1:
			return model.StatsGranularityHour, nil
		case spanDays <= 62:
			return model.StatsGranularityDay, nil
		case spanDays <= 1096: // Up to 3 years -> monthly bars
			return model.StatsGranularityMonth, nil
		default:
			return model.StatsGranularityYear, nil
		}
	}

	switch requested {
	case model.StatsGranularityHour:
		if spanDays > 3 {
			return "", fmt.Errorf("--by hour is limited to ranges up to 3 days (selected range: %d days); use --by day instead", spanDays)
		}
	case model.StatsGranularityDay:
		if spanDays < 2 {
			return "", fmt.Errorf("--by day requires a range of at least 2 days; use --by hour for a single day")
		}
		if spanDays > 62 {
			return "", fmt.Errorf("--by day is limited to ranges up to 62 days (selected range: %d days); use --by week or --by month instead", spanDays)
		}
	case model.StatsGranularityWeek:
		if spanDays < 7 {
			return "", fmt.Errorf("--by week requires a range of at least 7 days (selected range: %d days); use --by day instead", spanDays)
		}
		if spanDays > 732 {
			return "", fmt.Errorf("--by week is limited to ranges up to 2 years (selected range: %d days); use --by month or --by year instead", spanDays)
		}
	case model.StatsGranularityMonth:
		if spanDays < 2 {
			return "", fmt.Errorf("--by month requires a range of at least 2 days; use --by hour for a single day")
		}
		if spanDays > 3660 {
			return "", fmt.Errorf("--by month is limited to ranges up to 10 years (selected range: %d days); use --by year instead", spanDays)
		}
	case model.StatsGranularityYear:
		if spanYears < 2 {
			return "", fmt.Errorf("--by year requires a multi-year range; use --by month or --by week for a single year")
		}
	}

	return requested, nil
}

func buildStatsBreakdown(
	by model.StatsGranularity,
	rangeStart, rangeEnd time.Time,
	hourSlotCounts, dayCounts, weekCounts, monthCounts, yearCounts map[int]int,
) (string, []model.StatsBreakdownBucket) {
	loc := rangeStart.Location()
	spanDays := calcInclusiveCalendarDays(rangeStart, rangeEnd)

	switch by {
	case model.StatsGranularityHour:
		startHour := time.Date(rangeStart.Year(), rangeStart.Month(), rangeStart.Day(), rangeStart.Hour(), 0, 0, 0, loc)
		endHour := time.Date(rangeEnd.Year(), rangeEnd.Month(), rangeEnd.Day(), rangeEnd.Hour(), 0, 0, 0, loc)
		multiDay := spanDays > 1

		var buckets []model.StatsBreakdownBucket
		for cur := startHour; !cur.After(endHour); cur = cur.Add(time.Hour) {
			y, m, d := cur.Date()
			label := cur.Format("15:00")
			if multiDay {
				label = cur.Format("Jan 02 15:00")
			}
			buckets = append(buckets, model.StatsBreakdownBucket{
				Label: label,
				Count: hourSlotCounts[makeDayKey(y, int(m), d)*100+cur.Hour()],
			})
		}
		return "Hourly Breakdown", buckets

	case model.StatsGranularityDay:
		cur := time.Date(rangeStart.Year(), rangeStart.Month(), rangeStart.Day(), 0, 0, 0, 0, loc)
		end := time.Date(rangeEnd.Year(), rangeEnd.Month(), rangeEnd.Day(), 0, 0, 0, 0, loc)

		buckets := make([]model.StatsBreakdownBucket, 0, spanDays)
		for !cur.After(end) {
			y, m, d := cur.Date()
			buckets = append(buckets, model.StatsBreakdownBucket{
				Label: cur.Format("Jan 02"),
				Count: dayCounts[makeDayKey(y, int(m), d)],
			})
			cur = cur.AddDate(0, 0, 1)
		}
		return "Daily Breakdown", buckets

	case model.StatsGranularityWeek:
		startDay := time.Date(rangeStart.Year(), rangeStart.Month(), rangeStart.Day(), 0, 0, 0, 0, loc)
		endDay := time.Date(rangeEnd.Year(), rangeEnd.Month(), rangeEnd.Day(), 0, 0, 0, 0, loc)
		weekdayOffset := (int(startDay.Weekday()) + 6) % 7
		curMonday := startDay.AddDate(0, 0, -weekdayOffset)

		singleYear := rangeStart.Year() == rangeEnd.Year()
		var buckets []model.StatsBreakdownBucket
		seenWeeks := make(map[int]struct{})

		for !curMonday.After(endDay) {
			isoYear, isoWeek := curMonday.ISOWeek()
			key := isoYear*100 + isoWeek
			if _, ok := seenWeeks[key]; !ok {
				seenWeeks[key] = struct{}{}
				label := fmt.Sprintf("%04d-W%02d", isoYear, isoWeek)
				if singleYear {
					label = fmt.Sprintf("W%02d (%s)", isoWeek, curMonday.Format("Jan 02"))
				}
				buckets = append(buckets, model.StatsBreakdownBucket{
					Label: label,
					Count: weekCounts[key],
				})
			}
			curMonday = curMonday.AddDate(0, 0, 7)
		}
		return "Weekly Breakdown", buckets

	case model.StatsGranularityYear:
		buckets := make([]model.StatsBreakdownBucket, 0, rangeEnd.Year()-rangeStart.Year()+1)
		for y := rangeStart.Year(); y <= rangeEnd.Year(); y++ {
			buckets = append(buckets, model.StatsBreakdownBucket{
				Label: fmt.Sprintf("%d", y),
				Count: yearCounts[y],
			})
		}
		return "Yearly Breakdown", buckets

	default: // model.StatsGranularityMonth
		startMonth := time.Date(rangeStart.Year(), rangeStart.Month(), 1, 0, 0, 0, 0, loc)
		endMonth := time.Date(rangeEnd.Year(), rangeEnd.Month(), 1, 0, 0, 0, 0, loc)
		singleYear := startMonth.Year() == endMonth.Year()

		var buckets []model.StatsBreakdownBucket
		for cur := startMonth; !cur.After(endMonth); cur = cur.AddDate(0, 1, 0) {
			y, m, _ := cur.Date()
			label := cur.Format("2006-01")
			if singleYear {
				label = cur.Format("Jan")
			}
			buckets = append(buckets, model.StatsBreakdownBucket{
				Label: label,
				Count: monthCounts[y*100+int(m)],
			})
		}
		return "Monthly Breakdown", buckets
	}
}

func findPeak[K comparable](counts map[K]int) (K, int) {
	var bestKey K
	var bestVal int
	for k, v := range counts {
		if v > bestVal {
			bestKey, bestVal = k, v
		}
	}
	return bestKey, bestVal
}

func normalizeKey(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

func calcInclusiveCalendarDays(start, end time.Time) int {
	s := time.Date(start.Year(), start.Month(), start.Day(), 12, 0, 0, 0, start.Location())
	e := time.Date(end.Year(), end.Month(), end.Day(), 12, 0, 0, 0, end.Location())
	if e.Before(s) {
		return 1
	}
	return int(e.Sub(s).Hours()/24) + 1
}
