package cmd

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/output"
	"github.com/mbagusaditya/scrobbles-cli/internal/period"
	"github.com/mbagusaditya/scrobbles-cli/internal/ui"
)

var (
	wrappedDate  string
	wrappedYear  int
	wrappedMonth int
	wrappedLimit int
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
	wrappedCmd.Flags().BoolVar(&wrappedCopy, "copy", false, "Copy the generated wrapped output (JSON or plain text) to clipboard")
}

func runWrapped(cmd *cobra.Command, args []string) error {
	format := getOutputFormat()
	if format == output.FormatCSV {
		return output.UnsupportedCSVError("wrapped")
	}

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
	if format == output.FormatJSON {
		var outWriter io.Writer = os.Stdout
		if wrappedCopy {
			outWriter = io.MultiWriter(os.Stdout, &outBuf)
		}
		p := &output.Period{
			Label: periodLabel,
			From:  fromTime.Format(time.RFC3339),
			To:    toTime.Format(time.RFC3339),
		}
		if err := output.WriteEnvelope(outWriter, "wrapped", p, report); err != nil {
			return err
		}
	} else {
		renderWrappedText(os.Stdout, report)
		if wrappedCopy {
			renderWrappedPlain(&outBuf, report)
		}
	}

	if wrappedCopy {
		if err := copyToClipboard(outBuf.String()); err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, ui.Success.Render("✓ Copied wrapped report to clipboard."))
	}

	return nil
}

func renderWrappedText(w io.Writer, report *model.WrappedReport) {
	if report.Stats == nil || report.Stats.TotalScrobbles == 0 {
		fmt.Fprintln(w, ui.HeroCard("SCROBBLES WRAPPED", report.PeriodLabel, nil))
		fmt.Fprintln(w)
		fmt.Fprintln(w, ui.Empty("No scrobble data for this period."))
		return
	}

	st := report.Stats
	totalHours := st.TotalDurationMs / (1000 * 60 * 60)
	remMinutes := (st.TotalDurationMs / (1000 * 60)) % 60

	// 1. Hero Card with KPI Strip
	tiles := []string{
		ui.StatTile("Total Plays", formatNumber(st.TotalScrobbles), 15),
		ui.StatTile("Listening Time", fmt.Sprintf("%sh %dm", formatNumber(int(totalHours)), remMinutes), 18),
		ui.StatTile("Active Days", fmt.Sprintf("%d / %d", st.ActiveDays, st.TotalDays), 14),
	}
	if report.LongestStreak.Days > 0 {
		tiles = append(tiles, ui.StatTile("Longest Streak", fmt.Sprintf("%d days", report.LongestStreak.Days), 16))
	}
	fmt.Fprintln(w, ui.HeroCard("SCROBBLES WRAPPED", report.PeriodLabel, tiles))
	fmt.Fprintln(w)

	// 2. Library Overview & Highlights side-by-side
	overviewBody := ui.KeyValues([]ui.KV{
		{Label: "Unique Tracks", Value: formatNumber(st.TotalTracks)},
		{Label: "Unique Artists", Value: formatNumber(st.TotalArtists)},
		{Label: "Unique Albums", Value: formatNumber(st.TotalAlbums)},
		{Label: "Avg / Active Day", Value: fmt.Sprintf("%.1f plays", st.AvgPerDay)},
	})

	highlights := make([]ui.KV, 0, 5)
	if report.TopArtistShare.Name != "" {
		highlights = append(highlights, ui.KV{
			Label:     "Top Obsession",
			Value:     fmt.Sprintf("%s (%.1f%%)", report.TopArtistShare.Name, report.TopArtistShare.SharePct),
			Highlight: true,
		})
	}
	if report.SingleDayBinge.Count > 0 {
		highlights = append(highlights, ui.KV{
			Label: "Peak Binge",
			Value: fmt.Sprintf("%s (%d plays, %s)",
				ui.Truncate(report.SingleDayBinge.Title, 22),
				report.SingleDayBinge.Count,
				report.SingleDayBinge.Date,
			),
		})
	}
	if st.PeakDayDate != "" {
		highlights = append(highlights, ui.KV{
			Label: "Busiest Day",
			Value: fmt.Sprintf("%s (%s plays)", st.PeakDayDate, formatNumber(st.PeakDayHits)),
		})
	}
	highlights = append(highlights, ui.KV{
		Label: "Prime Hour",
		Value: fmt.Sprintf("%02d:00 - %02d:59", st.PeakHour, st.PeakHour),
	})
	if report.LongestStreak.Days > 0 {
		highlights = append(highlights, ui.KV{
			Label: "Streak Start",
			Value: report.LongestStreak.StartDate,
		})
	}

	leftCard := ui.Card("Library", overviewBody, 34)
	rightCard := ui.Card("Highlights", ui.KeyValues(highlights), 54)
	fmt.Fprintln(w, ui.HorizontalPair(leftCard, rightCard))

	// 3. Top Podiums (unified ui.Table layout with dynamic headings)
	printWrappedSection(w, "Artists", "Artist", report.TopArtists)
	printWrappedSection(w, "Tracks", "Title", report.TopTracks)
	printWrappedSection(w, "Albums", "Title", report.TopAlbums)

	// 4. Monthly Breakdown (Multi-month / Yearly mode only)
	if !report.IsMonthly && len(report.MonthlyTrend) > 0 {
		fmt.Fprintln(w)
		fmt.Fprintln(w, ui.SectionHeading("Monthly Breakdown"))

		maxCount := 0
		labelWidth := ui.MaxVisualWidth(len(report.MonthlyTrend), func(i int) string {
			return report.MonthlyTrend[i].Label
		})
		for _, b := range report.MonthlyTrend {
			if b.Count > maxCount {
				maxCount = b.Count
			}
		}

		const maxBarWidth = 28
		for _, b := range report.MonthlyTrend {
			isPeak := maxCount > 0 && b.Count == maxCount
			bar := ui.MiniBar(b.Count, maxCount, maxBarWidth, isPeak)
			countStyled := ui.Value.Render(formatNumber(b.Count))
			if isPeak {
				countStyled = ui.Highlight.Render(formatNumber(b.Count) + " ★")
			}
			fmt.Fprintf(w, "%s %s %s %s\n",
				ui.Label.Render(ui.PadRight(b.Label, labelWidth)),
				ui.Border.Render("│"),
				bar,
				countStyled,
			)
		}
	}
}

func renderWrappedPlain(w io.Writer, report *model.WrappedReport) {
	fmt.Fprintf(w, "SCROBBLES WRAPPED · %s\n", report.PeriodLabel)
	if report.Stats == nil || report.Stats.TotalScrobbles == 0 {
		fmt.Fprintln(w)
		fmt.Fprintln(w, "No scrobble data for this period.")
		return
	}

	st := report.Stats
	totalHours := st.TotalDurationMs / (1000 * 60 * 60)
	remMinutes := (st.TotalDurationMs / (1000 * 60)) % 60

	fmt.Fprintln(w)
	fmt.Fprintf(w, "Total Plays      : %s\n", formatNumber(st.TotalScrobbles))
	fmt.Fprintf(w, "Listening Time   : %sh %dm\n", formatNumber(int(totalHours)), remMinutes)
	fmt.Fprintf(w, "Active Days      : %d / %d\n", st.ActiveDays, st.TotalDays)
	if report.LongestStreak.Days > 0 {
		fmt.Fprintf(w, "Longest Streak   : %d days\n", report.LongestStreak.Days)
	}

	fmt.Fprintln(w)
	fmt.Fprintln(w, "Library")
	fmt.Fprintf(w, "Unique Tracks    : %s\n", formatNumber(st.TotalTracks))
	fmt.Fprintf(w, "Unique Artists   : %s\n", formatNumber(st.TotalArtists))
	fmt.Fprintf(w, "Unique Albums    : %s\n", formatNumber(st.TotalAlbums))
	fmt.Fprintf(w, "Avg / Active Day : %.1f plays\n", st.AvgPerDay)

	fmt.Fprintln(w)
	fmt.Fprintln(w, "Highlights")
	if report.TopArtistShare.Name != "" {
		fmt.Fprintf(w, "Top Obsession    : %s (%s)\n", report.TopArtistShare.Name, formatSharePct(report.TopArtistShare.SharePct))
	}
	if report.SingleDayBinge.Count > 0 {
		fmt.Fprintf(w, "Peak Binge       : %s (%d plays, %s)\n",
			report.SingleDayBinge.Title,
			report.SingleDayBinge.Count,
			report.SingleDayBinge.Date,
		)
	}
	if st.PeakDayDate != "" {
		fmt.Fprintf(w, "Busiest Day      : %s (%s plays)\n", st.PeakDayDate, formatNumber(st.PeakDayHits))
	}
	fmt.Fprintf(w, "Prime Hour       : %02d:00 - %02d:59\n", st.PeakHour, st.PeakHour)
	if report.LongestStreak.Days > 0 {
		fmt.Fprintf(w, "Streak Start     : %s\n", report.LongestStreak.StartDate)
	}

	printWrappedPlainSection(w, "Artists", report.TopArtists)
	printWrappedPlainSection(w, "Tracks", report.TopTracks)
	printWrappedPlainSection(w, "Albums", report.TopAlbums)

	if !report.IsMonthly && len(report.MonthlyTrend) > 0 {
		fmt.Fprintln(w)
		fmt.Fprintln(w, "Monthly Breakdown")

		maxCount := 0
		labelWidth := 0
		countWidth := 0
		for _, b := range report.MonthlyTrend {
			if b.Count > maxCount {
				maxCount = b.Count
			}
			if len(b.Label) > labelWidth {
				labelWidth = len(b.Label)
			}
			if cw := len(formatNumber(b.Count)); cw > countWidth {
				countWidth = cw
			}
		}

		for _, b := range report.MonthlyTrend {
			suffix := ""
			if maxCount > 0 && b.Count == maxCount {
				suffix = " ★"
			}
			fmt.Fprintf(w, "%-*s : %*s%s\n",
				labelWidth, b.Label,
				countWidth, formatNumber(b.Count),
				suffix,
			)
		}
	}
}

func printWrappedPlainSection(w io.Writer, label string, items []model.RankedShareItem) {
	if len(items) == 0 {
		return
	}

	fmt.Fprintln(w)
	fmt.Fprintf(w, "Top %d %s\n", len(items), label)
	for i, it := range items {
		name := it.Name
		if it.Detail != "" {
			name = fmt.Sprintf("%s - %s", it.Name, it.Detail)
		}
		fmt.Fprintf(w, "%d. %s (%s, %s)\n",
			i+1,
			name,
			formatNumber(it.Count),
			formatSharePct(it.SharePct),
		)
	}
}

func printWrappedSection(w io.Writer, label, nameHeader string, items []model.RankedShareItem) {
	if len(items) == 0 {
		return
	}

	fmt.Fprintln(w)
	fmt.Fprintln(w, ui.SectionHeading(fmt.Sprintf("Top %d %s", len(items), label)))

	hasDetail := false
	for _, it := range items {
		if it.Detail != "" {
			hasDetail = true
			break
		}
	}

	const shareBarWidth = 10
	var tbl *ui.Table
	if hasDetail {
		tbl = ui.NewTable(
			ui.Column{Header: "#", Align: ui.AlignRight},
			ui.Column{Header: nameHeader, Align: ui.AlignLeft, MaxW: 40},
			ui.Column{Header: "Artist", Align: ui.AlignLeft, MaxW: 20},
			ui.Column{Header: "Scrobbles", Align: ui.AlignRight},
			ui.Column{Header: "Share", Align: ui.AlignRight},
			ui.Column{Header: "Bar", Align: ui.AlignLeft},
		)
		for i, it := range items {
			tbl.AddRow(
				strconv.Itoa(i+1),
				it.Name,
				it.Detail,
				formatNumber(it.Count),
				formatSharePct(it.SharePct),
				renderShareBar(it.SharePct, shareBarWidth),
			)
		}
	} else {
		tbl = ui.NewTable(
			ui.Column{Header: "#", Align: ui.AlignRight},
			ui.Column{Header: nameHeader, Align: ui.AlignLeft, MaxW: 40},
			ui.Column{Header: "Scrobbles", Align: ui.AlignRight},
			ui.Column{Header: "Share", Align: ui.AlignRight},
			ui.Column{Header: "Bar", Align: ui.AlignLeft},
		)
		for i, it := range items {
			tbl.AddRow(
				strconv.Itoa(i+1),
				it.Name,
				formatNumber(it.Count),
				formatSharePct(it.SharePct),
				renderShareBar(it.SharePct, shareBarWidth),
			)
		}
	}

	fmt.Fprintln(w, tbl.String())
}

// renderShareBar renders a proportional bar for a percentage (0–100).
// Values below 0.5% render an empty bar so tiny shares do not appear inflated.
func renderShareBar(pct float64, width int) string {
	if width <= 0 {
		width = 10
	}
	if pct < 0.5 {
		return strings.Repeat("░", width)
	}

	filled := int(math.Round((pct / 100.0) * float64(width)))
	if filled < 1 {
		filled = 1
	}
	if filled > width {
		filled = width
	}
	return strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
}

func formatSharePct(pct float64) string {
	if pct > 0 && pct < 0.05 {
		return "<0.1%"
	}
	return fmt.Sprintf("%.1f%%", pct)
}
