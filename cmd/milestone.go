package cmd

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/output"
	"github.com/mbagusaditya/scrobbles-cli/internal/service"
	"github.com/mbagusaditya/scrobbles-cli/internal/ui"
)

var (
	milestoneStep    int64
	milestoneAt      int64
	milestoneMin     int64
	milestoneMax     int64
	milestoneLimit   int
	milestoneReverse bool
	milestoneNoPager bool
	milestoneCopy    bool

	milestoneTopStep    int64
	milestoneTopMin     int64
	milestoneTopMax     int64
	milestoneTopLimit   int
	milestoneTopReverse bool
	milestoneTopCopy    bool
)

type milestoneJSONEntry struct {
	Number   int64  `json:"number"`
	PlayedAt string `json:"played_at"`
	Title    string `json:"title"`
	Artist   string `json:"artist"`
	Album    string `json:"album,omitempty"`
}

type milestoneJSONReport struct {
	Step           int64                `json:"step"`
	TotalScrobbles int64                `json:"total_scrobbles"`
	TotalMatched   int                  `json:"total_matched"`
	Entries        []milestoneJSONEntry `json:"entries"`
}

type milestoneTopJSONEntry struct {
	Rank       int     `json:"rank"`
	Name       string  `json:"name"`
	Artist     string  `json:"artist,omitempty"`
	Count      int     `json:"count"`
	SharePct   float64 `json:"share_pct"`
	Milestones []int64 `json:"milestones"`
}

type milestoneTopJSONReport struct {
	Step            int64                   `json:"step"`
	TotalMilestones int                     `json:"total_milestones"`
	TotalScrobbles  int64                   `json:"total_scrobbles"`
	Entries         []milestoneTopJSONEntry `json:"entries"`
}

var milestoneCmd = &cobra.Command{
	Use:   "milestone",
	Short: "Show which tracks were played at chronological scrobble milestones",
	Long: `Inspect chronological scrobble milestones across your listening history.
By default, lists every milestone in increments of --step (must be a multiple of 100),
optionally bounded by --min and --max scrobble positions, looks up a single exact position with --at,
or ranks frequent milestone tracks/artists via 'milestone top'.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		format := getOutputFormat()
		if milestoneAt > 0 {
			if cmd.Flags().Changed("step") {
				return fmt.Errorf("--step and --at cannot be used together")
			}
			if cmd.Flags().Changed("min") || cmd.Flags().Changed("max") {
				return fmt.Errorf("--min and --max cannot be used with --at")
			}
			if cmd.Flags().Changed("limit") || cmd.Flags().Changed("reverse") {
				return fmt.Errorf("--limit and --reverse cannot be used with --at")
			}
		}
		if milestoneAt == 0 && (milestoneStep <= 0 || milestoneStep%100 != 0) {
			return fmt.Errorf("--step must be a positive multiple of 100 (e.g., 100, 500, 1000)")
		}
		if milestoneMin < 0 {
			return fmt.Errorf("--min cannot be negative")
		}
		if milestoneMax < 0 {
			return fmt.Errorf("--max cannot be negative")
		}
		if milestoneMin > 0 && milestoneMax > 0 && milestoneMin > milestoneMax {
			return fmt.Errorf("--min (%d) cannot be greater than --max (%d)", milestoneMin, milestoneMax)
		}
		if milestoneLimit < 0 {
			return fmt.Errorf("--limit cannot be negative")
		}

		svc, err := app.MilestoneService()
		if err != nil {
			return err
		}

		ctx := cmd.Context()
		var copyBuf bytes.Buffer
		outWriter := io.Writer(os.Stdout)
		if milestoneCopy {
			outWriter = io.MultiWriter(os.Stdout, &copyBuf)
		}

		if milestoneAt > 0 {
			entry, total, err := svc.GetMilestoneAt(ctx, milestoneAt)
			if err != nil {
				return err
			}

			switch format {
			case output.FormatJSON:
				var data any
				if entry != nil {
					data = milestoneJSONEntry{
						Number:   entry.Number,
						PlayedAt: entry.PlayedAt.Format(time.RFC3339),
						Title:    entry.Title,
						Artist:   entry.Artist,
						Album:    entry.Album,
					}
				}
				if err := output.WriteEnvelope(outWriter, "milestone", nil, map[string]any{
					"total_scrobbles": total,
					"entry":           data,
				}); err != nil {
					return err
				}
				if milestoneCopy {
					return copyOutput(copyBuf.String(), "milestone report", false)
				}
				return nil

			case output.FormatCSV:
				headers := []string{"number", "played_at", "title", "artist", "album"}
				var rows [][]string
				if entry != nil {
					rows = append(rows, []string{
						strconv.FormatInt(entry.Number, 10),
						entry.PlayedAt.Format(time.RFC3339),
						entry.Title,
						entry.Artist,
						entry.Album,
					})
				}
				if err := output.WriteCSV(outWriter, headers, rows); err != nil {
					return err
				}
				if milestoneCopy {
					return copyOutput(copyBuf.String(), "milestone report", false)
				}
				return nil
			}

			if entry == nil {
				fmt.Println(ui.Empty(fmt.Sprintf("Scrobble #%s has not been reached yet (current total: %s scrobbles).",
					formatNumber(int(milestoneAt)), formatNumber(int(total)))))
				return nil
			}

			fmt.Fprintln(outWriter, ui.Header(fmt.Sprintf("Scrobble Milestone #%s", formatNumber(int(entry.Number)))))
			rows := []ui.KV{
				{Label: "Track", Value: entry.Title, Highlight: true},
				{Label: "Artist", Value: entry.Artist},
			}
			if strings.TrimSpace(entry.Album) != "" {
				rows = append(rows, ui.KV{Label: "Album", Value: entry.Album})
			}
			rows = append(rows,
				ui.KV{Label: "Played At", Value: entry.PlayedAt.Format("2006-01-02 15:04:05")},
				ui.KV{Label: "Total Library", Value: fmt.Sprintf("%s scrobbles", formatNumber(int(total)))},
			)
			fmt.Fprintln(outWriter, ui.KeyValues(rows))
			if milestoneCopy {
				return copyOutput(copyBuf.String(), fmt.Sprintf("milestone #%s", formatNumber(int(entry.Number))), true)
			}
			return nil
		}

		report, err := svc.GetMilestones(ctx, model.MilestoneFilter{
			Step:    milestoneStep,
			Min:     milestoneMin,
			Max:     milestoneMax,
			Limit:   milestoneLimit,
			Reverse: milestoneReverse,
		})
		if err != nil {
			return err
		}

		switch format {
		case output.FormatJSON:
			entries := make([]milestoneJSONEntry, 0, len(report.Entries))
			for _, e := range report.Entries {
				entries = append(entries, milestoneJSONEntry{
					Number:   e.Number,
					PlayedAt: e.PlayedAt.Format(time.RFC3339),
					Title:    e.Title,
					Artist:   e.Artist,
					Album:    e.Album,
				})
			}
			if err := output.WriteEnvelope(outWriter, "milestone", nil, milestoneJSONReport{
				Step:           report.Step,
				TotalScrobbles: report.TotalScrobbles,
				TotalMatched:   report.TotalMatched,
				Entries:        entries,
			}); err != nil {
				return err
			}
			if milestoneCopy {
				return copyOutput(copyBuf.String(), "milestones report", false)
			}
			return nil

		case output.FormatCSV:
			headers := []string{"number", "played_at", "title", "artist"}
			rows := make([][]string, 0, len(report.Entries))
			for _, e := range report.Entries {
				rows = append(rows, []string{
					strconv.FormatInt(e.Number, 10),
					e.PlayedAt.Format(time.RFC3339),
					e.Title,
					e.Artist,
				})
			}
			if err := output.WriteCSV(outWriter, headers, rows); err != nil {
				return err
			}
			if milestoneCopy {
				return copyOutput(copyBuf.String(), "milestones report", false)
			}
			return nil
		}

		headerMeta := fmt.Sprintf("Step: %s | Total: %s",
			formatNumber(int(report.Step)), formatNumber(int(report.TotalScrobbles)))
		if milestoneMin > 0 || milestoneMax > 0 {
			headerMeta += fmt.Sprintf(" | Range: %s", formatMilestoneBoundsLabel(milestoneMin, milestoneMax))
		}
		if len(report.Entries) < report.TotalMatched {
			headerMeta += fmt.Sprintf(" | Showing %d of %d", len(report.Entries), report.TotalMatched)
		}

		titleLine := ui.Header(fmt.Sprintf("Scrobble Milestones (%s)", headerMeta))

		if len(report.Entries) == 0 {
			fmt.Println(titleLine)
			if milestoneMin > 0 || milestoneMax > 0 {
				fmt.Println(ui.Empty(fmt.Sprintf("No milestones found in range %s (step: %s, total library: %s scrobbles).",
					formatMilestoneBoundsLabel(milestoneMin, milestoneMax),
					formatNumber(int(report.Step)),
					formatNumber(int(report.TotalScrobbles)),
				)))
			} else {
				fmt.Println(ui.Empty(fmt.Sprintf("No milestones reached yet (minimum required: %s scrobbles).",
					formatNumber(int(report.Step)))))
			}
			return nil
		}

		tbl := ui.NewTable(
			ui.Column{Header: "Milestone", Align: ui.AlignRight},
			ui.Column{Header: "Played At", Align: ui.AlignLeft},
			ui.Column{Header: "Track", Align: ui.AlignLeft, MaxW: 44},
			ui.Column{Header: "Artist", Align: ui.AlignLeft, MaxW: 24},
		)
		for _, e := range report.Entries {
			tbl.AddRow(
				"#"+formatNumber(int(e.Number)),
				e.PlayedAt.Format("2006-01-02 15:04"),
				e.Title,
				e.Artist,
			)
		}

		tblHeader, tblBody := tbl.Split()
		stickyHeader := titleLine + "\n" + tblHeader

		nextMilestone := ((report.TotalScrobbles / report.Step) + 1) * report.Step
		remaining := nextMilestone - report.TotalScrobbles
		footerHint := ui.Tip(fmt.Sprintf("Next milestone: #%s (%s scrobbles remaining)",
			formatNumber(int(nextMilestone)), formatNumber(int(remaining))))

		if milestoneCopy {
			fullText := stickyHeader + "\n" + tblBody + "\n\n" + footerHint
			if err := copyOutput(fullText, "milestones report", true); err != nil {
				return err
			}
		}

		const pagerThreshold = 20
		if len(report.Entries) <= pagerThreshold || milestoneNoPager || format != output.FormatTable {
			fmt.Println(stickyHeader)
			fmt.Println(tblBody)
			fmt.Println()
			fmt.Println(footerHint)
			return nil
		}

		return ui.Page(stickyHeader, tblBody, footerHint, false)
	},
}

var milestoneTopCmd = &cobra.Command{
	Use:   "top [track|artist]",
	Short: "Rank tracks or artists that appeared most often at milestone positions",
	Long: `Rank tracks or artists by how many times they were played at chronological milestone positions
for a given --step interval (e.g., --step 100 or --step 1000), optionally bounded by --min and --max.
Defaults to ranking tracks when invoked without a subcommand.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runMilestoneTop(cmd, "Track")
	},
}

var milestoneTopTrackCmd = &cobra.Command{
	Use:   "track",
	Short: "Rank tracks by milestone appearances",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runMilestoneTop(cmd, "Track")
	},
}

var milestoneTopArtistCmd = &cobra.Command{
	Use:   "artist",
	Short: "Rank artists by milestone appearances",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runMilestoneTop(cmd, "Artist")
	},
}

func runMilestoneTop(cmd *cobra.Command, targetType string) error {
	format := getOutputFormat()
	if milestoneTopStep <= 0 || milestoneTopStep%100 != 0 {
		return fmt.Errorf("--step must be a positive multiple of 100 (e.g., 100, 500, 1000)")
	}
	if milestoneTopMin < 0 {
		return fmt.Errorf("--min cannot be negative")
	}
	if milestoneTopMax < 0 {
		return fmt.Errorf("--max cannot be negative")
	}
	if milestoneTopMin > 0 && milestoneTopMax > 0 && milestoneTopMin > milestoneTopMax {
		return fmt.Errorf("--min (%d) cannot be greater than --max (%d)", milestoneTopMin, milestoneTopMax)
	}
	if milestoneTopLimit < 0 {
		return fmt.Errorf("--limit cannot be negative")
	}

	svc, err := app.MilestoneService()
	if err != nil {
		return err
	}

	filter := model.MilestoneTopFilter{
		Step:    milestoneTopStep,
		Min:     milestoneTopMin,
		Max:     milestoneTopMax,
		Limit:   milestoneTopLimit,
		Reverse: milestoneTopReverse,
	}

	ctx := cmd.Context()
	var report *model.MilestoneTopReport
	switch targetType {
	case "Artist":
		report, err = svc.GetTopMilestoneArtists(ctx, filter)
	default:
		report, err = svc.GetTopMilestoneTracks(ctx, filter)
	}
	if err != nil {
		return err
	}

	var copyBuf bytes.Buffer
	outWriter := io.Writer(os.Stdout)
	if milestoneTopCopy {
		outWriter = io.MultiWriter(os.Stdout, &copyBuf)
	}

	switch format {
	case output.FormatJSON:
		entries := make([]milestoneTopJSONEntry, 0, len(report.Entries))
		for i, item := range report.Entries {
			pct := 0.0
			if report.TotalMilestones > 0 {
				pct = (float64(item.Count) / float64(report.TotalMilestones)) * 100
			}
			entries = append(entries, milestoneTopJSONEntry{
				Rank:       i + 1,
				Name:       item.Name,
				Artist:     item.Detail,
				Count:      item.Count,
				SharePct:   pct,
				Milestones: item.Milestones,
			})
		}
		if err := output.WriteEnvelope(outWriter, fmt.Sprintf("milestone top %s", strings.ToLower(targetType)), nil, milestoneTopJSONReport{
			Step:            report.Step,
			TotalMilestones: report.TotalMilestones,
			TotalScrobbles:  report.TotalScrobbles,
			Entries:         entries,
		}); err != nil {
			return err
		}
		if milestoneTopCopy {
			return copyOutput(copyBuf.String(), fmt.Sprintf("top milestone %ss", strings.ToLower(targetType)), false)
		}
		return nil

	case output.FormatCSV:
		headers := []string{"rank", "name", "artist", "hits", "share_pct", "milestones"}
		rows := make([][]string, 0, len(report.Entries))
		for i, item := range report.Entries {
			pct := 0.0
			if report.TotalMilestones > 0 {
				pct = (float64(item.Count) / float64(report.TotalMilestones)) * 100
			}
			nums := make([]string, len(item.Milestones))
			for j, n := range item.Milestones {
				nums[j] = strconv.FormatInt(n, 10)
			}
			rows = append(rows, []string{
				strconv.Itoa(i + 1),
				item.Name,
				item.Detail,
				strconv.Itoa(item.Count),
				fmt.Sprintf("%.1f", pct),
				strings.Join(nums, ";"),
			})
		}
		if err := output.WriteCSV(outWriter, headers, rows); err != nil {
			return err
		}
		if milestoneTopCopy {
			return copyOutput(copyBuf.String(), fmt.Sprintf("top milestone %ss", strings.ToLower(targetType)), false)
		}
		return nil
	}

	prefix := "Top"
	if milestoneTopReverse {
		prefix = "Bottom"
	}

	headerMeta := fmt.Sprintf("Step: %s", formatNumber(int(report.Step)))
	if milestoneTopMin > 0 || milestoneTopMax > 0 {
		headerMeta += fmt.Sprintf(" | Range: %s", formatMilestoneBoundsLabel(milestoneTopMin, milestoneTopMax))
	}
	headerMeta += fmt.Sprintf(" | Milestones Evaluated: %s", formatNumber(report.TotalMilestones))

	fmt.Fprintln(outWriter, ui.Header(fmt.Sprintf("%s Milestone %ss (%s)", prefix, targetType, headerMeta)))

	if len(report.Entries) == 0 {
		if milestoneTopMin > 0 || milestoneTopMax > 0 {
			fmt.Println(ui.Empty(fmt.Sprintf("No milestones found in range %s (step: %s, total library: %s scrobbles).",
				formatMilestoneBoundsLabel(milestoneTopMin, milestoneTopMax),
				formatNumber(int(report.Step)),
				formatNumber(int(report.TotalScrobbles)),
			)))
		} else {
			fmt.Println(ui.Empty(fmt.Sprintf("No milestones reached yet (minimum required: %s scrobbles).",
				formatNumber(int(report.Step)))))
		}
		return nil
	}

	hasDetail := false
	for _, item := range report.Entries {
		if item.Detail != "" {
			hasDetail = true
			break
		}
	}

	var tbl *ui.Table
	if hasDetail {
		tbl = ui.NewTable(
			ui.Column{Header: "#", Align: ui.AlignRight},
			ui.Column{Header: targetType, Align: ui.AlignLeft, MaxW: 40},
			ui.Column{Header: "Artist", Align: ui.AlignLeft, MaxW: 20},
			ui.Column{Header: "Hits", Align: ui.AlignRight},
			ui.Column{Header: "Share", Align: ui.AlignRight},
			ui.Column{Header: "Milestones", Align: ui.AlignLeft},
		)
		for i, item := range report.Entries {
			pct := (float64(item.Count) / float64(report.TotalMilestones)) * 100
			tbl.AddRow(
				strconv.Itoa(i+1),
				item.Name,
				item.Detail,
				fmt.Sprintf("%d×", item.Count),
				fmt.Sprintf("%.1f%%", pct),
				formatMilestoneNumbers(item.Milestones, 5),
			)
		}
	} else {
		tbl = ui.NewTable(
			ui.Column{Header: "#", Align: ui.AlignRight},
			ui.Column{Header: targetType, Align: ui.AlignLeft, MaxW: 40},
			ui.Column{Header: "Hits", Align: ui.AlignRight},
			ui.Column{Header: "Share", Align: ui.AlignRight},
			ui.Column{Header: "Milestones", Align: ui.AlignLeft},
		)
		for i, item := range report.Entries {
			pct := (float64(item.Count) / float64(report.TotalMilestones)) * 100
			tbl.AddRow(
				strconv.Itoa(i+1),
				item.Name,
				fmt.Sprintf("%d×", item.Count),
				fmt.Sprintf("%.1f%%", pct),
				formatMilestoneNumbers(item.Milestones, 5),
			)
		}
	}

	fmt.Fprintln(outWriter, tbl.String())
	if milestoneTopCopy {
		return copyOutput(copyBuf.String(), fmt.Sprintf("top milestone %ss", strings.ToLower(targetType)), true)
	}
	return nil
}

func formatMilestoneBoundsLabel(minPos, maxPos int64) string {
	switch {
	case minPos > 0 && maxPos > 0:
		return fmt.Sprintf("#%s..#%s", formatNumber(int(minPos)), formatNumber(int(maxPos)))
	case minPos > 0:
		return fmt.Sprintf(">=#%s", formatNumber(int(minPos)))
	case maxPos > 0:
		return fmt.Sprintf("<=#%s", formatNumber(int(maxPos)))
	default:
		return ""
	}
}

func formatMilestoneNumbers(nums []int64, maxShow int) string {
	if len(nums) == 0 {
		return ""
	}
	shown := nums
	truncated := 0
	if maxShow > 0 && len(nums) > maxShow {
		shown = nums[:maxShow]
		truncated = len(nums) - maxShow
	}

	parts := make([]string, len(shown))
	for i, n := range shown {
		parts[i] = "#" + formatNumber(int(n))
	}

	res := strings.Join(parts, ", ")
	if truncated > 0 {
		res += fmt.Sprintf(", +%d more", truncated)
	}
	return res
}

func init() {
	milestoneCmd.Flags().Int64Var(&milestoneStep, "step", service.DefaultMilestoneStep, "Milestone interval (must be a positive multiple of 100)")
	milestoneCmd.Flags().Int64Var(&milestoneAt, "at", 0, "Inspect the exact N-th chronological scrobble (1-based)")
	milestoneCmd.Flags().Int64Var(&milestoneMin, "min", 0, "Minimum scrobble position to include (inclusive, 0 = none)")
	milestoneCmd.Flags().Int64Var(&milestoneMax, "max", 0, "Maximum scrobble position to include (inclusive, 0 = none)")
	milestoneCmd.Flags().IntVarP(&milestoneLimit, "limit", "n", 0, "Maximum number of milestones to display (0 = all)")
	milestoneCmd.Flags().BoolVarP(&milestoneReverse, "reverse", "r", false, "Display milestones in descending order (latest first)")
	milestoneCmd.Flags().BoolVar(&milestoneNoPager, "no-pager", false, "Print all milestones directly without interactive scrolling")
	milestoneCmd.Flags().BoolVar(&milestoneCopy, "copy", false, "Copy the generated milestones report to clipboard")

	milestoneTopCmd.PersistentFlags().Int64Var(&milestoneTopStep, "step", service.DefaultMilestoneStep, "Milestone interval to evaluate (must be a positive multiple of 100)")
	milestoneTopCmd.PersistentFlags().Int64Var(&milestoneTopMin, "min", 0, "Minimum scrobble position to include (inclusive, 0 = none)")
	milestoneTopCmd.PersistentFlags().Int64Var(&milestoneTopMax, "max", 0, "Maximum scrobble position to include (inclusive, 0 = none)")
	milestoneTopCmd.PersistentFlags().IntVarP(&milestoneTopLimit, "limit", "n", 10, "Number of ranked rows to display (0 = all)")
	milestoneTopCmd.PersistentFlags().BoolVarP(&milestoneTopReverse, "reverse", "r", false, "Sort in ascending order (fewest milestone appearances first)")
	milestoneTopCmd.PersistentFlags().BoolVar(&milestoneTopCopy, "copy", false, "Copy the generated milestone leaderboard to clipboard")

	milestoneCmd.AddCommand(milestoneTopCmd)
	milestoneTopCmd.AddCommand(milestoneTopTrackCmd)
	milestoneTopCmd.AddCommand(milestoneTopArtistCmd)

	rootCmd.AddCommand(milestoneCmd)
}
