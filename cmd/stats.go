package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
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
listening habits (daily average, peak day, peak hour, and repeat ratio), and a visual time-series breakdown.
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

	fromTime, toTime, periodLabel, err := parsePeriodRange(PeriodOptions{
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

	var activeRatio float64
	if stats.TotalDays > 0 {
		activeRatio = (float64(stats.ActiveDays) / float64(stats.TotalDays)) * 100.0
	}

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
	fmt.Printf("Unique Albums     : %s\n\n", formatNumber(stats.TotalAlbums))

	fmt.Println("--- Listening Habit ---")
	fmt.Printf("Avg / Active Day  : %.1f scrobbles/day\n", stats.AvgPerDay)
	if stats.TotalDays > 1 {
		fmt.Printf("Active Days       : %d / %d days (%.1f%%)\n", stats.ActiveDays, stats.TotalDays, activeRatio)
	} else {
		fmt.Printf("Active Days       : %d day\n", stats.ActiveDays)
	}

	if stats.PeakDayDate != "" {
		fmt.Printf("Peak Day          : %s (%s scrobbles)\n", stats.PeakDayDate, formatNumber(stats.PeakDayHits))
	}
	fmt.Printf("Peak Hour         : %02d:00 - %02d:00\n", stats.PeakHour, (stats.PeakHour+1)%24)
	fmt.Printf("Repeat Ratio      : %.1fx per track\n", stats.RepeatRatio)

	if len(stats.Breakdown) > 0 {
		title := stats.BreakdownTitle
		if title == "" {
			title = "Breakdown"
		}
		fmt.Printf("\n--- %s ---\n", title)

		maxCount := 0
		labelWidth := 0
		for _, b := range stats.Breakdown {
			if b.Count > maxCount {
				maxCount = b.Count
			}
			if len(b.Label) > labelWidth {
				labelWidth = len(b.Label)
			}
		}

		const maxBarWidth = 28
		for _, b := range stats.Breakdown {
			barLen := 0
			if maxCount > 0 && b.Count > 0 {
				barLen = (b.Count * maxBarWidth) / maxCount
				if barLen == 0 {
					barLen = 1
				}
			}
			bar := strings.Repeat("█", barLen)
			fmt.Printf("  %-*s | %-28s %s\n", labelWidth, b.Label, bar, formatNumber(b.Count))
		}
	}

	return nil
}
