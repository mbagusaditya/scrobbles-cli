package cmd

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/period"
	"github.com/mbagusaditya/scrobbles-cli/internal/service"
)

var (
	statsDate      string
	statsFrom      string
	statsTo        string
	statsDay       bool
	statsWeek      bool
	statsMonth     bool
	statsYear      bool
	statsYesterday bool
	statsLastWeek  bool
	statsLastMonth bool
	statsLastYear  bool
	statsBy        string
)

var statsCmd = &cobra.Command{
	Use:   "stats",
	Short: "Display aggregated scrobble listening statistics",
	Long: `Display a summary of total scrobbles, unique library counts, listening time (actual/estimated),
top entity concentration, listening habits (active hours/days, peak day/hour, repeat ratio, longest session),
daypart and day-of-week rhythms, and a visual time-series breakdown.
Supports --date builder (e.g., --date 2026-05, --date "2026-05-01 +5d", or --date 2026-05-01+5d),
--from/--to ranges, relative presets (--day, --week, --month, --year, --yesterday, --last-week, --last-month, --last-year),
and custom breakdown grouping via --by (hour, day, week, month, year).
Without flags, statistics are calculated across all-time history.`,
	Args: cobra.NoArgs,
	RunE: runStats,
}

func init() {
	rootCmd.AddCommand(statsCmd)

	statsCmd.Flags().StringVar(&statsDate, "date", "", "Date range builder (e.g., \"2026-05\", \"2026-05-01 +5d\", \"yesterday\")")
	statsCmd.Flags().StringVar(&statsFrom, "from", "", "Start date boundary (format: YYYY-MM-DD)")
	statsCmd.Flags().StringVar(&statsTo, "to", "", "End date boundary (format: YYYY-MM-DD)")
	statsCmd.Flags().BoolVar(&statsDay, "day", false, "Today's statistics")
	statsCmd.Flags().BoolVar(&statsWeek, "week", false, "Last 7 days statistics")
	statsCmd.Flags().BoolVar(&statsMonth, "month", false, "Current month statistics (since the 1st)")
	statsCmd.Flags().BoolVar(&statsYear, "year", false, "Current year statistics (since Jan 1)")
	statsCmd.Flags().BoolVar(&statsYesterday, "yesterday", false, "Yesterday's statistics")
	statsCmd.Flags().BoolVar(&statsLastWeek, "last-week", false, "Previous 7-day period statistics")
	statsCmd.Flags().BoolVar(&statsLastMonth, "last-month", false, "Previous calendar month statistics")
	statsCmd.Flags().BoolVar(&statsLastYear, "last-year", false, "Previous calendar year statistics")
	statsCmd.Flags().StringVar(&statsBy, "by", "", "Breakdown grouping interval: hour, day, week, month, or year (default: auto)")
}

func runStats(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()

	granularity, err := service.ParseStatsGranularity(statsBy)
	if err != nil {
		return err
	}

	fromTime, toTime, periodLabel, err := period.ParseRange(period.Options{
		Date:      statsDate,
		From:      statsFrom,
		To:        statsTo,
		Day:       statsDay,
		Week:      statsWeek,
		Month:     statsMonth,
		Year:      statsYear,
		Yesterday: statsYesterday,
		LastWeek:  statsLastWeek,
		LastMonth: statsLastMonth,
		LastYear:  statsLastYear,
	})
	if err != nil {
		return err
	}

	statsSvc, err := app.StatsService()
	if err != nil {
		return humanizeError(err)
	}

	stats, err := statsSvc.GetStats(ctx, model.StatsFilter{
		From: fromTime,
		To:   toTime,
		By:   granularity,
	})
	if err != nil {
		return humanizeError(err)
	}

	if stats.TotalScrobbles == 0 {
		fmt.Println("=== Scrobbles Statistics ===")
		fmt.Printf("Period: %s\n\n", periodLabel)
		fmt.Println("No scrobble records found for this period.")
		return nil
	}

	totalHours := float64(stats.TotalDurationMs) / (1000.0 * 60.0 * 60.0)
	totalDaysListening := totalHours / 24.0

	fmt.Println("=== Scrobbles Statistics ===")
	if periodLabel == "All Time" && !stats.FirstScrobble.IsZero() {
		fmt.Printf("Period            : All Time (%s to %s)\n\n",
			stats.FirstScrobble.Format("2006-01-02"),
			stats.LastScrobble.Format("2006-01-02"))
	} else {
		fmt.Printf("Period            : %s\n\n", periodLabel)
	}

	fmt.Println("--- Overview ---")
	fmt.Printf("Total Scrobbles   : %s\n", formatNumber(stats.TotalScrobbles))
	if stats.ActualDurationCount == stats.TotalScrobbles || stats.ActualDurationRatio >= 99.95 {
		fmt.Printf("Listening Time    : %.1f Hours (%.1f Days)\n", totalHours, totalDaysListening)
	} else if stats.ActualDurationCount > 0 {
		fmt.Printf("Listening Time    : ~%.1f Hours (~%.1f Days) [%.1f%% actual duration]\n",
			totalHours, totalDaysListening, stats.ActualDurationRatio)
	} else {
		fmt.Printf("Estimated Time    : ~%.1f Hours (~%.1f Days) [est. 3.5m/track]\n",
			totalHours, totalDaysListening)
	}
	fmt.Printf("Unique Tracks     : %s\n", formatNumber(stats.TotalTracks))
	fmt.Printf("Unique Artists    : %s\n", formatNumber(stats.TotalArtists))
	fmt.Printf("Unique Albums     : %s\n", formatNumber(stats.TotalAlbums))
	if stats.TopArtist.Count > 0 {
		fmt.Printf("Top Artist        : %s (%s plays, %.1f%%)\n",
			stats.TopArtist.Name, formatNumber(stats.TopArtist.Count), stats.TopArtist.SharePct)
	}
	if stats.TopTrack.Count > 0 {
		fmt.Printf("Top Track         : %s - %s (%s plays, %.1f%%)\n",
			stats.TopTrack.Name, stats.TopTrack.Detail, formatNumber(stats.TopTrack.Count), stats.TopTrack.SharePct)
	}

	fmt.Println("\n--- Listening Habit ---")
	if stats.TotalDays > 1 {
		activeRatio := (float64(stats.ActiveDays) / float64(stats.TotalDays)) * 100.0
		fmt.Printf("Avg / Active Day  : %.1f scrobbles/day\n", stats.AvgPerDay)
		fmt.Printf("Active Days       : %d / %d days (%.1f%%)\n", stats.ActiveDays, stats.TotalDays, activeRatio)
		if stats.PeakDayDate != "" {
			fmt.Printf("Peak Day          : %s (%s scrobbles)\n", stats.PeakDayDate, formatNumber(stats.PeakDayHits))
		}
	} else {
		activeHourRatio := (float64(stats.ActiveHours) / 24.0) * 100.0
		fmt.Printf("Active Hours      : %d / 24 hours (%.1f%%)\n", stats.ActiveHours, activeHourRatio)
	}
	fmt.Printf("Peak Hour         : %02d:00 - %02d:00\n", stats.PeakHour, (stats.PeakHour+1)%24)
	fmt.Printf("Repeat Ratio      : %.1fx per track\n", stats.RepeatRatio)
	if stats.LongestSession.Plays > 0 {
		fmt.Printf("Longest Session   : %s (%s plays, %s)\n",
			formatSessionDuration(stats.LongestSession.DurationMs),
			formatNumber(stats.LongestSession.Plays),
			formatSessionWindow(stats.LongestSession.Start, stats.LongestSession.End, stats.TotalDays == 1),
		)
	}

	if len(stats.Dayparts) > 0 {
		renderStatsBarSection("Time of Day", stats.Dayparts, stats.TotalScrobbles, 20)
	}

	if len(stats.DayOfWeek) > 0 {
		renderStatsBarSection("Day of Week", stats.DayOfWeek, stats.TotalScrobbles, 20)
	}

	if len(stats.Breakdown) > 0 {
		title := stats.BreakdownTitle
		if title == "" {
			title = "Breakdown"
		}
		renderStatsBarSection(title, stats.Breakdown, 0, 28)
	}

	return nil
}

func renderStatsBarSection(title string, buckets []model.StatsBreakdownBucket, shareTotal int, maxBarWidth int) {
	fmt.Printf("\n--- %s ---\n", title)

	maxCount := 0
	labelWidth := 0
	for _, b := range buckets {
		if b.Count > maxCount {
			maxCount = b.Count
		}
		if len(b.Label) > labelWidth {
			labelWidth = len(b.Label)
		}
	}

	for _, b := range buckets {
		barLen := 0
		if maxCount > 0 && b.Count > 0 {
			barLen = (b.Count * maxBarWidth) / maxCount
			if barLen == 0 {
				barLen = 1
			}
		}
		bar := strings.Repeat("█", barLen)
		if shareTotal > 0 {
			pct := (float64(b.Count) / float64(shareTotal)) * 100.0
			fmt.Printf("%-*s | %-*s %6s (%4.1f%%)\n", labelWidth, b.Label, maxBarWidth, bar, formatNumber(b.Count), pct)
		} else {
			fmt.Printf("%-*s | %-*s %s\n", labelWidth, b.Label, maxBarWidth, bar, formatNumber(b.Count))
		}
	}
}

func formatSessionDuration(ms int64) string {
	totalMin := int(ms / (1000 * 60))
	if totalMin < 1 {
		return "<1m"
	}
	hours := totalMin / 60
	mins := totalMin % 60
	if hours == 0 {
		return fmt.Sprintf("%dm", mins)
	}
	return fmt.Sprintf("%dh %02dm", hours, mins)
}

func formatSessionWindow(start, end time.Time, singleDay bool) string {
	sameDate := start.Year() == end.Year() && start.Month() == end.Month() && start.Day() == end.Day()
	if singleDay && sameDate {
		return fmt.Sprintf("%s - %s", start.Format("15:04"), end.Format("15:04"))
	}
	if sameDate {
		return fmt.Sprintf("%s - %s", start.Format("2006-01-02 15:04"), end.Format("15:04"))
	}
	return fmt.Sprintf("%s - %s", start.Format("2006-01-02 15:04"), end.Format("2006-01-02 15:04"))
}
