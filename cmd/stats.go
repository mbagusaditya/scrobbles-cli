package cmd

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/output"
	"github.com/mbagusaditya/scrobbles-cli/internal/period"
	"github.com/mbagusaditya/scrobbles-cli/internal/service"
	"github.com/mbagusaditya/scrobbles-cli/internal/ui"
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
	statsCompare   bool
	statsCopy      bool
)

type statsJSONResponse struct {
	Stats      *model.StatsResult `json:"stats"`
	ComparedTo *output.Period     `json:"compared_to,omitempty"`
	PrevStats  *model.StatsResult `json:"prev_stats,omitempty"`
}

var statsCmd = &cobra.Command{
	Use:   "stats",
	Short: "Display aggregated scrobble listening statistics",
	Long: `Display a summary of total scrobbles, unique library counts, listening time (actual/estimated),
top entity concentration, listening habits (active hours/days, peak day/hour, repeat ratio, longest session),
daypart and day-of-week rhythms, and a visual time-series breakdown.
Supports --date builder (e.g., --date 2026-05, --date "2026-05-01 +5d", or --date 2026-05-01+5d),
--from/--to ranges, relative presets (--day, --week, --month, --year, --yesterday, --last-week, --last-month, --last-year),
period-over-period comparison via --compare, and custom breakdown grouping via --by (hour, day, week, month, year).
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
	statsCmd.Flags().BoolVar(&statsCompare, "compare", false, "Compare metrics against the immediately preceding equivalent period")
	statsCmd.Flags().BoolVar(&statsCopy, "copy", false, "Copy the generated stats report to clipboard")
}

func runStats(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()
	format := getOutputFormat()
	if format == output.FormatCSV {
		return output.UnsupportedCSVError("stats")
	}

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

	var prevFrom, prevTo time.Time
	var prevLabel string
	if statsCompare {
		prevFrom, prevTo, prevLabel, err = period.PreviousRange(fromTime, toTime)
		if err != nil {
			return err
		}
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

	var prevStats *model.StatsResult
	if statsCompare {
		prevStats, err = statsSvc.GetStats(ctx, model.StatsFilter{
			From: prevFrom,
			To:   prevTo,
			By:   granularity,
		})
		if err != nil {
			return humanizeError(err)
		}
	}

	var outBuf bytes.Buffer
	outWriter := io.Writer(os.Stdout)
	if statsCopy {
		outWriter = io.MultiWriter(os.Stdout, &outBuf)
	}

	if format == output.FormatJSON {
		p := &output.Period{Label: periodLabel}
		if !fromTime.IsZero() {
			p.From = fromTime.Format(time.RFC3339)
		}
		if !toTime.IsZero() {
			p.To = toTime.Format(time.RFC3339)
		}
		resp := statsJSONResponse{Stats: stats}
		if statsCompare && prevStats != nil {
			resp.ComparedTo = &output.Period{
				Label: prevLabel,
				From:  prevFrom.Format(time.RFC3339),
				To:    prevTo.Format(time.RFC3339),
			}
			resp.PrevStats = prevStats
		}
		if err := output.WriteEnvelope(outWriter, "stats", p, resp); err != nil {
			return err
		}
		if statsCopy {
			return copyOutput(outBuf.String(), "stats report", false)
		}
		return nil
	}

	fmt.Fprintln(outWriter, ui.Header("Scrobbles Statistics"))

	if stats.TotalScrobbles == 0 {
		fmt.Fprintln(outWriter, ui.StatusLine("Period", periodLabel, ui.StatusNeutral))
		if statsCompare {
			fmt.Fprintln(outWriter, ui.StatusLine("Compared To", prevLabel, ui.StatusNeutral))
		}
		fmt.Fprintln(outWriter)
		fmt.Fprintln(outWriter, ui.Empty("No scrobble records found for this period."))
		if statsCopy {
			return copyOutput(outBuf.String(), "stats report", true)
		}
		return nil
	}

	totalHours := float64(stats.TotalDurationMs) / (1000.0 * 60.0 * 60.0)
	totalDaysListening := totalHours / 24.0

	displayPeriod := periodLabel
	if periodLabel == "All Time" && !stats.FirstScrobble.IsZero() {
		displayPeriod = fmt.Sprintf("All Time (%s to %s)",
			stats.FirstScrobble.Format("2006-01-02"),
			stats.LastScrobble.Format("2006-01-02"))
	}
	fmt.Fprintln(outWriter, ui.StatusLine("Period", displayPeriod, ui.StatusNeutral))
	if statsCompare {
		fmt.Fprintln(outWriter, ui.StatusLine("Compared To", prevLabel, ui.StatusNeutral))
	}
	fmt.Fprintln(outWriter)

	var timeLabel, timeValue string
	if stats.ActualDurationCount == stats.TotalScrobbles || stats.ActualDurationRatio >= 99.95 {
		timeLabel = "Listening Time"
		timeValue = fmt.Sprintf("%.1f Hours (%.1f Days)", totalHours, totalDaysListening)
	} else if stats.ActualDurationCount > 0 {
		timeLabel = "Listening Time"
		timeValue = fmt.Sprintf("~%.1f Hours (~%.1f Days) [%.1f%% actual duration]",
			totalHours, totalDaysListening, stats.ActualDurationRatio)
	} else {
		timeLabel = "Estimated Time"
		timeValue = fmt.Sprintf("~%.1f Hours (~%.1f Days) [est. 3.5m/track]",
			totalHours, totalDaysListening)
	}

	scrobbleVal := formatNumber(stats.TotalScrobbles)
	trackVal := formatNumber(stats.TotalTracks)
	artistVal := formatNumber(stats.TotalArtists)
	albumVal := formatNumber(stats.TotalAlbums)
	if prevStats != nil {
		prevHours := float64(prevStats.TotalDurationMs) / (1000.0 * 60.0 * 60.0)
		scrobbleVal += " " + formatDeltaPct(float64(stats.TotalScrobbles), float64(prevStats.TotalScrobbles))
		timeValue += " " + formatDeltaPct(totalHours, prevHours)
		trackVal += " " + formatDeltaPct(float64(stats.TotalTracks), float64(prevStats.TotalTracks))
		artistVal += " " + formatDeltaPct(float64(stats.TotalArtists), float64(prevStats.TotalArtists))
		albumVal += " " + formatDeltaPct(float64(stats.TotalAlbums), float64(prevStats.TotalAlbums))
	}

	overviewRows := []ui.KV{
		{Label: "Total Scrobbles", Value: scrobbleVal, Highlight: true},
		{Label: timeLabel, Value: timeValue},
		{Label: "Unique Tracks", Value: trackVal},
		{Label: "Unique Artists", Value: artistVal},
		{Label: "Unique Albums", Value: albumVal},
	}
	if stats.TopArtist.Count > 0 {
		overviewRows = append(overviewRows, ui.KV{
			Label: "Top Artist",
			Value: fmt.Sprintf("%s (%s plays, %.1f%%)",
				stats.TopArtist.Name, formatNumber(stats.TopArtist.Count), stats.TopArtist.SharePct),
		})
	}
	if stats.TopTrack.Count > 0 {
		overviewRows = append(overviewRows, ui.KV{
			Label: "Top Track",
			Value: fmt.Sprintf("%s - %s (%s plays, %.1f%%)",
				stats.TopTrack.Name, stats.TopTrack.Detail, formatNumber(stats.TopTrack.Count), stats.TopTrack.SharePct),
		})
	}

	fmt.Fprintln(outWriter, ui.SectionHeading("Overview"))
	fmt.Fprintln(outWriter, ui.KeyValues(overviewRows))
	fmt.Fprintln(outWriter)

	habitRows := make([]ui.KV, 0, 6)
	if stats.TotalDays > 1 {
		activeRatio := (float64(stats.ActiveDays) / float64(stats.TotalDays)) * 100.0
		avgVal := fmt.Sprintf("%.1f scrobbles/day", stats.AvgPerDay)
		if prevStats != nil {
			avgVal += " " + formatDeltaPct(stats.AvgPerDay, prevStats.AvgPerDay)
		}
		habitRows = append(habitRows,
			ui.KV{Label: "Avg / Active Day", Value: avgVal},
			ui.KV{Label: "Active Days", Value: fmt.Sprintf("%d / %d days (%.1f%%)", stats.ActiveDays, stats.TotalDays, activeRatio)},
		)
		if stats.PeakDayDate != "" {
			habitRows = append(habitRows, ui.KV{
				Label: "Peak Day",
				Value: fmt.Sprintf("%s (%s scrobbles)", stats.PeakDayDate, formatNumber(stats.PeakDayHits)),
			})
		}
	} else {
		activeHourRatio := (float64(stats.ActiveHours) / 24.0) * 100.0
		habitRows = append(habitRows, ui.KV{
			Label: "Active Hours",
			Value: fmt.Sprintf("%d / 24 hours (%.1f%%)", stats.ActiveHours, activeHourRatio),
		})
	}

	repeatVal := fmt.Sprintf("%.1fx per track", stats.RepeatRatio)
	if prevStats != nil {
		repeatVal += " " + formatDeltaPct(stats.RepeatRatio, prevStats.RepeatRatio)
	}
	habitRows = append(habitRows,
		ui.KV{Label: "Peak Hour", Value: fmt.Sprintf("%02d:00 - %02d:00", stats.PeakHour, (stats.PeakHour+1)%24)},
		ui.KV{Label: "Repeat Ratio", Value: repeatVal},
	)
	if stats.LongestSession.Plays > 0 {
		habitRows = append(habitRows, ui.KV{
			Label: "Longest Session",
			Value: fmt.Sprintf("%s (%s plays, %s)",
				formatSessionDuration(stats.LongestSession.DurationMs),
				formatNumber(stats.LongestSession.Plays),
				formatSessionWindow(stats.LongestSession.Start, stats.LongestSession.End, stats.TotalDays == 1),
			),
		})
	}

	fmt.Fprintln(outWriter, ui.SectionHeading("Listening Habit"))
	fmt.Fprintln(outWriter, ui.KeyValues(habitRows))

	if len(stats.Dayparts) > 0 {
		renderStatsBarSection(outWriter, "Time of Day", stats.Dayparts, stats.TotalScrobbles, 20)
	}

	if len(stats.DayOfWeek) > 0 {
		renderStatsBarSection(outWriter, "Day of Week", stats.DayOfWeek, stats.TotalScrobbles, 20)
	}

	if len(stats.Breakdown) > 0 {
		title := stats.BreakdownTitle
		if title == "" {
			title = "Breakdown"
		}
		renderStatsBarSection(outWriter, title, stats.Breakdown, 0, 28)
	}

	if statsCopy {
		return copyOutput(outBuf.String(), "stats report", true)
	}
	return nil
}

func formatDeltaPct(cur, prev float64) string {
	if prev <= 0 {
		if cur > 0 {
			return ui.Success.Render("(NEW)")
		}
		return ui.Muted.Render("(—)")
	}
	pct := ((cur - prev) / prev) * 100.0
	if pct > 0.05 {
		return ui.Success.Render(fmt.Sprintf("(+%.1f%%)", pct))
	}
	if pct < -0.05 {
		return ui.Error.Render(fmt.Sprintf("(%.1f%%)", pct))
	}
	return ui.Muted.Render("(0.0%)")
}

func renderStatsBarSection(w io.Writer, title string, buckets []model.StatsBreakdownBucket, shareTotal int, maxBarWidth int) {
	fmt.Fprintln(w)
	fmt.Fprintln(w, ui.SectionHeading(title))

	maxCount := 0
	labelWidth := ui.MaxVisualWidth(len(buckets), func(i int) string {
		return buckets[i].Label
	})
	for _, b := range buckets {
		if b.Count > maxCount {
			maxCount = b.Count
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
		bar := ui.Highlight.Render(strings.Repeat("█", barLen)) + strings.Repeat(" ", maxBarWidth-barLen)
		label := ui.Label.Render(ui.PadRight(b.Label, labelWidth))
		sep := ui.Border.Render("│")
		countStr := ui.Value.Render(ui.PadLeft(formatNumber(b.Count), 6))

		if shareTotal > 0 {
			pct := (float64(b.Count) / float64(shareTotal)) * 100.0
			fmt.Fprintf(w, "%s %s %s %s %s\n", label, sep, bar, countStr, ui.Muted.Render(fmt.Sprintf("(%4.1f%%)", pct)))
		} else {
			fmt.Fprintf(w, "%s %s %s %s\n", label, sep, bar, ui.Value.Render(formatNumber(b.Count)))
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
