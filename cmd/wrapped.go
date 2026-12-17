package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/period"
)

var (
	wrappedDate  string
	wrappedYear  int
	wrappedMonth int
	wrappedLimit int
	wrappedJSON  bool
	wrappedCopy  bool
)

var wrappedCmd = &cobra.Command{
	Use:   "wrapped",
	Short: "Display annual, monthly, or custom date-range retrospective music reports",
	Long: `Display a retrospective music listening summary for a full year,
a specific calendar month (--year and --month), or any flexible window
built with --date (e.g., --date 2026-05, --date "2026-01 +3m", or --date 2026-01+3m).

Examples:
  scrobbles wrapped                      # Current year
  scrobbles wrapped --year 2026          # All of 2026
  scrobbles wrapped --year 2026 --month 02
  scrobbles wrapped --date 2026-05       # May 2026
  scrobbles wrapped --date "2026-01 +3m" # Q1 2026 (Jan-Mar)
  scrobbles wrapped --year 2026 --json --copy`,
	Args: cobra.NoArgs,
	RunE: runWrapped,
}

func init() {
	rootCmd.AddCommand(wrappedCmd)

	wrappedCmd.Flags().StringVar(&wrappedDate, "date", "", "Date range builder (e.g., \"2026-05\", \"2026-01 +3m\")")
	wrappedCmd.Flags().IntVar(&wrappedYear, "year", 0, "Retrospective calendar year (default: current year)")
	wrappedCmd.Flags().IntVar(&wrappedMonth, "month", 0, "Specific calendar month 1-12 (e.g., --month 01)")
	wrappedCmd.Flags().IntVarP(&wrappedLimit, "limit", "n", 10, "Number of Top Artists/Tracks/Albums podiums (default 10, max 15)")
	wrappedCmd.Flags().BoolVar(&wrappedJSON, "json", false, "Output the wrapped report as formatted JSON")
	wrappedCmd.Flags().BoolVar(&wrappedCopy, "copy", false, "Copy the generated wrapped output (JSON or text) to clipboard")
}

func runWrapped(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()
	limit := normalizeLimit(wrappedLimit, 10, 15)

	var (
		fromTime    time.Time
		toTime      time.Time
		periodLabel string
		isMonthly   bool
		err         error
	)

	if strings.TrimSpace(wrappedDate) != "" {
		if wrappedYear != 0 || wrappedMonth != 0 {
			return fmt.Errorf("--date cannot be combined with --year or --month")
		}
		fromTime, toTime, periodLabel, err = period.ParseDateBuilder(wrappedDate)
		if err != nil {
			return err
		}
		// Hide multi-month bar breakdown when the window spans <= 62 days.
		isMonthly = toTime.Sub(fromTime) <= 62*24*time.Hour
	} else {
		fromTime, toTime, periodLabel, isMonthly, err = period.ParseCalendar(wrappedYear, wrappedMonth)
		if err != nil {
			return err
		}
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

	var outBuf bytes.Buffer
	var outWriter io.Writer = os.Stdout
	if wrappedCopy {
		outWriter = io.MultiWriter(os.Stdout, &outBuf)
	}

	if wrappedJSON {
		enc := json.NewEncoder(outWriter)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			return err
		}
	} else {
		renderWrappedText(outWriter, report, limit)
	}

	if wrappedCopy {
		if err := copyToClipboard(outBuf.String()); err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, "✓ Copied wrapped report to clipboard.")
	}

	return nil
}

func renderWrappedText(w io.Writer, report *model.WrappedReport, limit int) {
	fmt.Fprintf(w, "=== Scrobbles Wrapped: %s ===\n\n", report.PeriodLabel)
	if report.Stats == nil || report.Stats.TotalScrobbles == 0 {
		fmt.Fprintln(w, "No scrobble data for this period.")
		return
	}

	st := report.Stats
	totalHours := st.TotalDurationMs / (1000 * 60 * 60)
	remMinutes := (st.TotalDurationMs / (1000 * 60)) % 60

	// 1. Overview
	fmt.Fprintln(w, "[ Overview ]")
	fmt.Fprintf(w, "  Total Scrobbles : %s plays (%s unique tracks, %s artists, %s albums)\n",
		formatNumber(st.TotalScrobbles),
		formatNumber(st.TotalTracks),
		formatNumber(st.TotalArtists),
		formatNumber(st.TotalAlbums),
	)
	fmt.Fprintf(w, "  Listening Time  : %s hours %d minutes\n", formatNumber(int(totalHours)), remMinutes)
	fmt.Fprintf(w, "  Active Days     : %d / %d days (average %.1f plays/active day)\n",
		st.ActiveDays, st.TotalDays, st.AvgPerDay)

	// 2. Highlights & Obsession
	fmt.Fprintln(w, "\n[ Highlights ]")
	if report.TopArtistShare.Name != "" {
		fmt.Fprintf(w, "  Top Obsession   : %s (%.1f%% of total plays)\n",
			report.TopArtistShare.Name, report.TopArtistShare.SharePct)
	}
	if report.SingleDayBinge.Count > 0 {
		fmt.Fprintf(w, "  Peak Single-Day : %s - %s (%d plays on %s)\n",
			report.SingleDayBinge.Artist,
			report.SingleDayBinge.Title,
			report.SingleDayBinge.Count,
			report.SingleDayBinge.Date,
		)
	}
	if st.PeakDayDate != "" {
		fmt.Fprintf(w, "  Busiest Day     : %s (%s plays)\n", st.PeakDayDate, formatNumber(st.PeakDayHits))
	}
	fmt.Fprintf(w, "  Prime Hour      : %02d:00 - %02d:59\n", st.PeakHour, st.PeakHour)

	// Longest streak
	if report.LongestStreak.Days > 0 {
		fmt.Fprintf(w, "  Longest Streak  : %d days starting on %s\n",
			report.LongestStreak.Days,
			report.LongestStreak.StartDate)
	}

	// 3. Top Podiums
	printWrappedSection(w, fmt.Sprintf("Top %d Artists", limit), report.TopArtists, true)
	printWrappedSection(w, fmt.Sprintf("Top %d Tracks", limit), report.TopTracks, false)
	printWrappedSection(w, fmt.Sprintf("Top %d Albums", limit), report.TopAlbums, false)

	// 4. Monthly Breakdown (Multi-month / Yearly mode only)
	if !report.IsMonthly && len(report.MonthlyTrend) > 0 {
		fmt.Fprintln(w, "\n[ Monthly Breakdown ]")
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
			fmt.Fprintf(w, "  %s | %-28s %s\n", b.Label, bar, formatNumber(b.Count))
		}
	}
}

func printWrappedSection(w io.Writer, title string, items []model.RankedShareItem, showShare bool) {
	if len(items) == 0 {
		return
	}
	fmt.Fprintf(w, "\n[ %s ]\n", title)

	names := make([]string, len(items))
	for i, it := range items {
		names[i] = it.Name
	}
	colWidth := calcColumnWidth(names, 22, 40)

	for i, it := range items {
		nameCol := padRight(it.Name, colWidth)
		countCol := formatNumber(it.Count)

		if showShare {
			fmt.Fprintf(w, "  %2d. %s  %6s scrobbles (%.1f%%)\n", i+1, nameCol, countCol, it.SharePct)
		} else if it.Detail != "" {
			fmt.Fprintf(w, "  %2d. %s  by %s  %6s scrobbles\n", i+1, nameCol, padRight(it.Detail, 18), countCol)
		} else {
			fmt.Fprintf(w, "  %2d. %s  %6s scrobbles\n", i+1, nameCol, countCol)
		}
	}
}
