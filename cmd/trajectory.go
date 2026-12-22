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
	trajectoryBy     string
	trajectoryArtist string
	trajectoryDate   string
	trajectoryFrom   string
	trajectoryTo     string
	trajectoryCopy   bool
)

var trajectoryCmd = &cobra.Command{
	Use:   "trajectory <artist|track> <name>",
	Short: "Analyze listening lifecycle and momentum for an artist or track",
	Long: `Show discovery date, peak period, longest daily streak, momentum status
(Rising, Peak, Steady, Cooling Down, Resurging, Dormant), and a timeline bar chart
for a single artist or track. Uses fuzzy matching suggestions when no exact
match is found. Use --date YYYY-MM-DD to inspect momentum as of a past date.`,
}

var trajectoryArtistCmd = &cobra.Command{
	Use:   "artist <name>",
	Short: "Show lifecycle trajectory for an artist",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTrajectory(cmd, model.TrajectoryTargetArtist, args[0], "")
	},
}

var trajectoryTrackCmd = &cobra.Command{
	Use:   "track <title>",
	Short: "Show lifecycle trajectory for a track",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTrajectory(cmd, model.TrajectoryTargetTrack, args[0], trajectoryArtist)
	},
}

func init() {
	rootCmd.AddCommand(trajectoryCmd)
	trajectoryCmd.AddCommand(trajectoryArtistCmd)
	trajectoryCmd.AddCommand(trajectoryTrackCmd)

	trajectoryCmd.PersistentFlags().StringVar(&trajectoryBy, "by", "month", "Timeline granularity (month or week)")
	trajectoryCmd.PersistentFlags().StringVar(&trajectoryDate, "date", "", "Analyze history as of this date (format: YYYY-MM-DD)")
	trajectoryCmd.PersistentFlags().StringVar(&trajectoryFrom, "from", "", "Start date boundary for timeline (format: YYYY-MM-DD)")
	trajectoryCmd.PersistentFlags().StringVar(&trajectoryTo, "to", "", "End date boundary / as-of cutoff (format: YYYY-MM-DD)")
	trajectoryCmd.PersistentFlags().BoolVar(&trajectoryCopy, "copy", false, "Copy the generated trajectory report to clipboard")
	trajectoryTrackCmd.Flags().StringVarP(&trajectoryArtist, "artist", "a", "", "Disambiguate track by artist name")
}

func runTrajectory(cmd *cobra.Command, target model.TrajectoryTarget, query, artistHint string) error {
	format := getOutputFormat()
	if format == output.FormatCSV {
		return output.UnsupportedCSVError("trajectory")
	}

	gran := model.TrajectoryGranularity(strings.ToLower(strings.TrimSpace(trajectoryBy)))
	if gran != model.TrajectoryByMonth && gran != model.TrajectoryByWeek {
		return fmt.Errorf("invalid --by value %q (expected month or week)", trajectoryBy)
	}

	var fromTime, asOf time.Time
	rawDate := strings.TrimSpace(trajectoryDate)
	hasFromTo := strings.TrimSpace(trajectoryFrom) != "" || strings.TrimSpace(trajectoryTo) != ""
	if rawDate != "" && hasFromTo {
		return fmt.Errorf("--date cannot be combined with --from or --to")
	}
	if hasFromTo {
		parsedFrom, parsedTo, _, err := period.ParseDateRange(trajectoryFrom, trajectoryTo)
		if err != nil {
			return err
		}
		fromTime = parsedFrom
		asOf = parsedTo
	} else if rawDate != "" {
		parsed, err := time.ParseInLocation("2006-01-02", rawDate, time.Local)
		if err != nil {
			return fmt.Errorf("invalid --date %q (expected YYYY-MM-DD)", trajectoryDate)
		}
		asOf = time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 23, 59, 59, 999999999, time.Local)
	}

	svc, err := app.TrajectoryService()
	if err != nil {
		return humanizeError(err)
	}

	res, err := svc.GetTrajectory(cmd.Context(), model.TrajectoryFilter{
		Target:      target,
		Query:       query,
		ArtistHint:  artistHint,
		Granularity: gran,
		From:        fromTime,
		AsOf:        asOf,
		Now:         time.Now(),
	})
	if err != nil {
		return humanizeError(err)
	}

	var outBuf bytes.Buffer
	outWriter := io.Writer(os.Stdout)
	if trajectoryCopy {
		outWriter = io.MultiWriter(os.Stdout, &outBuf)
	}

	if format == output.FormatJSON {
		var p *output.Period
		if !fromTime.IsZero() || !res.AsOf.IsZero() {
			p = &output.Period{}
			if !fromTime.IsZero() {
				p.From = fromTime.Format(time.RFC3339)
			}
			if !res.AsOf.IsZero() {
				p.Label = fmt.Sprintf("as of %s", res.AsOf.Format("2006-01-02"))
				p.To = res.AsOf.Format(time.RFC3339)
			} else {
				p.Label = fmt.Sprintf("Since %s", fromTime.Format("2006-01-02"))
			}
		}
		if err := output.WriteEnvelope(outWriter, fmt.Sprintf("trajectory %s", string(target)), p, res); err != nil {
			return err
		}
		if trajectoryCopy {
			return copyOutput(outBuf.String(), "trajectory report", false)
		}
		return nil
	}

	if len(res.Ambiguous) > 0 {
		fmt.Println(ui.Warning.Render(fmt.Sprintf("Ambiguous track title %q — found across multiple artists:", query)))
		fmt.Println()
		tbl := ui.NewTable(
			ui.Column{Header: "Title", Align: ui.AlignLeft},
			ui.Column{Header: "Artist", Align: ui.AlignLeft},
		)
		for _, a := range res.Ambiguous {
			tbl.AddRow(a.Name, a.Detail)
		}
		fmt.Println(tbl.String())
		fmt.Println()
		fmt.Println(ui.Tip("Re-run with --artist \"<name>\" to disambiguate."))
		return nil
	}

	if !res.Found {
		kind := "artist"
		if target == model.TrajectoryTargetTrack {
			kind = "track"
		}
		msg := fmt.Sprintf("No exact match found for %s %q.", kind, query)
		if !res.AsOf.IsZero() {
			msg = fmt.Sprintf("No exact match found for %s %q (as of %s).", kind, query, res.AsOf.Format("2006-01-02"))
		}
		fmt.Println(ui.Error.Render(msg))
		if len(res.Suggestions) > 0 {
			fmt.Println()
			fmt.Println(ui.SectionHeading("Did you mean"))
			for _, s := range res.Suggestions {
				if s.Detail != "" {
					fmt.Printf("  - %s by %s\n", ui.Highlight.Render(s.Name), ui.Value.Render(s.Detail))
				} else {
					fmt.Printf("  - %s\n", ui.Highlight.Render(s.Name))
				}
			}
		}
		return nil
	}

	heading := res.Name
	if res.Detail != "" {
		heading = fmt.Sprintf("%s — %s", res.Name, res.Detail)
	}
	if !res.AsOf.IsZero() {
		heading = fmt.Sprintf("%s (as of %s)", heading, res.AsOf.Format("2006-01-02"))
	}
	fmt.Fprintln(outWriter, ui.Header(fmt.Sprintf("Trajectory: %s", heading)))

	streakText := fmt.Sprintf("%d day", res.LongestStreakDays)
	if res.LongestStreakDays != 1 {
		streakText += "s"
	}
	if res.LongestStreakDays > 0 {
		streakText += fmt.Sprintf(" (%s to %s)", res.StreakStart.Format("2006-01-02"), res.StreakEnd.Format("2006-01-02"))
	}

	var lastPlayedText string
	switch res.DaysSinceLast {
	case 0:
		if !res.AsOf.IsZero() {
			lastPlayedText = fmt.Sprintf("%s (same day)", res.LastPlay.Format("2006-01-02"))
		} else {
			lastPlayedText = fmt.Sprintf("%s (today)", res.LastPlay.Format("2006-01-02"))
		}
	case 1:
		lastPlayedText = fmt.Sprintf("%s (1 day ago)", res.LastPlay.Format("2006-01-02"))
	default:
		lastPlayedText = fmt.Sprintf("%s (%s days ago)", res.LastPlay.Format("2006-01-02"), formatNumber(res.DaysSinceLast))
	}

	statusKind := ui.StatusNeutral
	switch res.Status {
	case model.StatusRising, model.StatusPeak:
		statusKind = ui.StatusSuccess
	case model.StatusResurging, model.StatusCoolingDown:
		statusKind = ui.StatusWarning
	}

	rows := []ui.KV{
		{Label: "Total Plays", Value: formatNumber(res.TotalPlays), Highlight: true},
		{Label: "First Played", Value: res.FirstPlay.Format("2006-01-02")},
		{Label: "Last Played", Value: lastPlayedText},
		{Label: "Peak Period", Value: fmt.Sprintf("%s (%s plays)", res.PeakLabel, formatNumber(res.PeakPlays))},
		{Label: "Longest Streak", Value: streakText},
		{Label: "Last 30d / Prev 30d", Value: fmt.Sprintf("%s / %s plays", formatNumber(res.Last30Plays), formatNumber(res.Prev30Plays))},
	}

	fmt.Fprintln(outWriter, ui.SectionHeading("Lifecycle Summary"))
	fmt.Fprintln(outWriter, ui.KeyValues(rows))

	maxLabel := ui.MaxVisualWidth(len(rows), func(i int) string {
		return rows[i].Label
	})
	statusText := fmt.Sprintf("%s (%s)", res.Status, formatMomentumReason(res))
	styledStatus := ui.Value.Render(statusText)
	switch statusKind {
	case ui.StatusSuccess:
		styledStatus = ui.Success.Render(statusText)
	case ui.StatusWarning:
		styledStatus = ui.Warning.Render(statusText)
	case ui.StatusError:
		styledStatus = ui.Error.Render(statusText)
	}
	fmt.Fprintln(outWriter, ui.Label.Render(ui.PadRight("Momentum", maxLabel))+ui.Muted.Render(" : ")+styledStatus)
	fmt.Fprintln(outWriter)

	title := "Monthly Timeline"
	if res.Granularity == model.TrajectoryByWeek {
		title = "Weekly Timeline"
	}
	fmt.Fprintln(outWriter, ui.SectionHeading(title))

	maxPlays := 0
	for _, b := range res.Buckets {
		if b.Plays > maxPlays {
			maxPlays = b.Plays
		}
	}

	const barMaxWidth = 24
	for _, b := range res.Buckets {
		barLen := 0
		if maxPlays > 0 && b.Plays > 0 {
			barLen = (b.Plays * barMaxWidth) / maxPlays
			if barLen == 0 {
				barLen = 1
			}
		}
		bar := ui.Highlight.Render(strings.Repeat("█", barLen)) + strings.Repeat(" ", barMaxWidth-barLen)
		peakMark := ""
		if b.Label == res.PeakLabel && b.Plays > 0 {
			peakMark = " " + ui.BadgeTag("PEAK")
		}
		fmt.Fprintf(outWriter, "%s │ %s %5s  (total: %s)%s\n",
			ui.Label.Render(b.Label),
			bar,
			formatNumber(b.Plays),
			formatNumber(b.Cumulative),
			peakMark,
		)
	}

	if trajectoryCopy {
		return copyOutput(outBuf.String(), "trajectory report", true)
	}
	return nil
}

func formatMomentumReason(res *model.TrajectoryResult) string {
	switch res.Status {
	case model.StatusDormant:
		return fmt.Sprintf("No plays in the last %s days", formatNumber(res.DaysSinceLast))
	case model.StatusPeak:
		return fmt.Sprintf("Last 30d (%s) is at or near peak 30d (%s)", formatNumber(res.Last30Plays), formatNumber(res.PeakRolling30Plays))
	case model.StatusResurging:
		return fmt.Sprintf("Returned after a ≥%d-day quiet gap", service.TrajectoryResurgeGap)
	case model.StatusRising:
		peakCtx := ""
		if res.PeakRolling30Plays > 0 {
			pct := (res.Last30Plays * 100) / res.PeakRolling30Plays
			peakCtx = fmt.Sprintf(", %d%% of peak 30d: %s", pct, formatNumber(res.PeakRolling30Plays))
		}
		if res.Prev30Plays == 0 {
			return fmt.Sprintf("Active again (%s plays in last 30d%s)", formatNumber(res.Last30Plays), peakCtx)
		}
		return fmt.Sprintf("Last 30d (%s) is up >20%% vs prev 30d (%s)%s", formatNumber(res.Last30Plays), formatNumber(res.Prev30Plays), peakCtx)
	case model.StatusSteady:
		return fmt.Sprintf("Last 30d (%s) is within ±20%% of prev 30d (%s)", formatNumber(res.Last30Plays), formatNumber(res.Prev30Plays))
	default:
		return fmt.Sprintf("Active, down >20%% vs prev 30d (%s in last 30d vs %s prev 30d)", formatNumber(res.Last30Plays), formatNumber(res.Prev30Plays))
	}
}
