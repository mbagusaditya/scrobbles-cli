package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
)

var (
	wrappedYear  int
	wrappedMonth int
	wrappedLimit int
)

var wrappedCmd = &cobra.Command{
	Use:   "wrapped",
	Short: "Display annual or monthly retrospective music reports",
	Long: `Display a retrospective music listening summary for a full year
or a specific calendar month (using --year and --month).

Examples:
  scrobbles wrapped                 # Current year
  scrobbles wrapped --year 2026     # All of 2026
  scrobbles wrapped --year 2026 --month 02`,
	RunE: runWrapped,
}

func init() {
	rootCmd.AddCommand(wrappedCmd)

	wrappedCmd.Flags().IntVar(&wrappedYear, "year", 0, "Retrospective calendar year (default: current year)")
	wrappedCmd.Flags().IntVar(&wrappedMonth, "month", 0, "Specific calendar month 1-12 (e.g., --month 01)")
	wrappedCmd.Flags().IntVarP(&wrappedLimit, "limit", "n", 10, "Number of Top Artists/Tracks/Albums podiums (default 10, max 15)")
}

func runWrapped(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()
	limit := normalizeLimit(wrappedLimit, 10, 15)

	fromTime, toTime, periodLabel, isMonthly, err := parseCalendarPeriod(wrappedYear, wrappedMonth)
	if err != nil {
		return err
	}

	wrappedSvc, err := app.WrappedService()
	if err != nil {
		return humanizeError(err)
	}

	report, err := wrappedSvc.Generate(ctx, model.WrappedFilter{
		From:        fromTime,
		To:          toTime,
		PeriodLabel: periodLabel,
		IsMonthly:   isMonthly,
		Limit:       limit,
	})
	if err != nil {
		return humanizeError(err)
	}

	fmt.Printf("=== Scrobbles Wrapped: %s ===\n\n", report.PeriodLabel)
	if report.Stats == nil || report.Stats.TotalScrobbles == 0 {
		fmt.Println("No scrobble data for this period.")
		return nil
	}

	st := report.Stats
	totalHours := st.TotalDurationMs / (1000 * 60 * 60)
	remMinutes := (st.TotalDurationMs / (1000 * 60)) % 60

	// 1. Overview
	fmt.Println("[ Overview ]")
	fmt.Printf("  Total Scrobbles : %s plays (%s unique tracks, %s artists, %s albums)\n",
		formatNumber(st.TotalScrobbles),
		formatNumber(st.TotalTracks),
		formatNumber(st.TotalArtists),
		formatNumber(st.TotalAlbums),
	)
	fmt.Printf("  Listening Time  : %s hours %d minutes\n", formatNumber(int(totalHours)), remMinutes)
	fmt.Printf("  Active Days     : %d / %d days (average %.1f plays/active day)\n",
		st.ActiveDays, st.TotalDays, st.AvgPerDay)

	// 2. Highlights & Obsession
	fmt.Println("\n[ Highlights ]")
	if report.TopArtistShare.Name != "" {
		fmt.Printf("  Top Obsession   : %s (%.1f%% of total plays)\n",
			report.TopArtistShare.Name, report.TopArtistShare.SharePct)
	}
	if report.SingleDayBinge.Count > 0 {
		fmt.Printf("  Peak Single-Day : %s - %s (%d plays on %s)\n",
			report.SingleDayBinge.Artist,
			report.SingleDayBinge.Title,
			report.SingleDayBinge.Count,
			report.SingleDayBinge.Date,
		)
	}
	if st.PeakDayDate != "" {
		fmt.Printf("  Busiest Day     : %s (%s plays)\n", st.PeakDayDate, formatNumber(st.PeakDayHits))
	}
	fmt.Printf("  Prime Hour      : %02d:00 - %02d:59\n", st.PeakHour, st.PeakHour)

	// NEW: Longest streak
	if report.LongestStreak.Days > 0 {
		fmt.Printf("  Longest Streak  : %d days starting on %s\n",
			report.LongestStreak.Days,
			report.LongestStreak.StartDate)
	}

	// 3. Top Podiums
	printWrappedSection(fmt.Sprintf("Top %d Artists", limit), report.TopArtists, true)
	printWrappedSection(fmt.Sprintf("Top %d Tracks", limit), report.TopTracks, false)
	printWrappedSection(fmt.Sprintf("Top %d Albums", limit), report.TopAlbums, false)

	// 4. Monthly Breakdown (Yearly mode only)
	if !report.IsMonthly && len(report.MonthlyTrend) > 0 {
		fmt.Println("\n[ Monthly Breakdown ]")
		maxCount := 0
		for _, b := range report.MonthlyTrend {
			if b.Count > maxCount {
				maxCount = b.Count
			}
		}
		const maxBarWidth = 28
		for _, b := range report.MonthlyTrend {
			barLen := 0
			if maxCount > 0 && b.Count > 0 {
				barLen = (b.Count * maxBarWidth) / maxCount
				if barLen == 0 {
					barLen = 1
				}
			}
			bar := strings.Repeat("█", barLen)
			fmt.Printf("  %s | %-28s %s\n", b.Label, bar, formatNumber(b.Count))
		}
	}

	return nil
}

func printWrappedSection(title string, items []model.RankedShareItem, showShare bool) {
	if len(items) == 0 {
		return
	}
	fmt.Printf("\n[ %s ]\n", title)

	names := make([]string, len(items))
	for i, it := range items {
		names[i] = it.Name
	}
	colWidth := calcColumnWidth(names, 22, 40)

	for i, it := range items {
		nameCol := padRight(it.Name, colWidth)
		countCol := formatNumber(it.Count)

		if showShare {
			fmt.Printf("  %2d. %s  %6s scrobbles (%.1f%%)\n", i+1, nameCol, countCol, it.SharePct)
		} else if it.Detail != "" {
			fmt.Printf("  %2d. %s  by %s  %6s scrobbles\n", i+1, nameCol, padRight(it.Detail, 18), countCol)
		} else {
			fmt.Printf("  %2d. %s  %6s scrobbles\n", i+1, nameCol, countCol)
		}
	}
}
