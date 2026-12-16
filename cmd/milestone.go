package cmd

import (
	"fmt"
	"strings"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/service"
	"github.com/spf13/cobra"
)

var (
	milestoneStep    int64
	milestoneAt      int64
	milestoneMin     int64
	milestoneMax     int64
	milestoneLimit   int
	milestoneReverse bool

	milestoneTopStep    int64
	milestoneTopMin     int64
	milestoneTopMax     int64
	milestoneTopLimit   int
	milestoneTopReverse bool
)

var milestoneCmd = &cobra.Command{
	Use:   "milestone",
	Short: "Show which tracks were played at chronological scrobble milestones",
	Long: `Inspect chronological scrobble milestones across your listening history.
By default, lists every milestone in increments of --step (must be a multiple of 100),
optionally bounded by --min and --max scrobble positions, looks up a single exact position with --at,
or ranks frequent milestone tracks/artists via 'milestone top'.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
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

		if milestoneAt > 0 {
			entry, total, err := svc.GetMilestoneAt(ctx, milestoneAt)
			if err != nil {
				return err
			}
			if entry == nil {
				fmt.Printf("Scrobble #%s has not been reached yet (current total: %s scrobbles).\n",
					formatNumber(int(milestoneAt)), formatNumber(int(total)))
				return nil
			}

			fmt.Printf("=== Scrobble Milestone #%s ===\n\n", formatNumber(int(entry.Number)))
			fmt.Printf("Track         : %s\n", entry.Title)
			fmt.Printf("Artist        : %s\n", entry.Artist)
			if strings.TrimSpace(entry.Album) != "" {
				fmt.Printf("Album         : %s\n", entry.Album)
			}
			fmt.Printf("Played At     : %s\n", entry.PlayedAt.Format("2006-01-02 15:04:05"))
			fmt.Printf("Total Library : %s scrobbles\n", formatNumber(int(total)))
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

		headerMeta := fmt.Sprintf("Step: %s | Total: %s",
			formatNumber(int(report.Step)), formatNumber(int(report.TotalScrobbles)))
		if milestoneMin > 0 || milestoneMax > 0 {
			headerMeta += fmt.Sprintf(" | Range: %s", formatMilestoneBoundsLabel(milestoneMin, milestoneMax))
		}
		if len(report.Entries) < report.TotalMatched {
			headerMeta += fmt.Sprintf(" | Showing %d of %d", len(report.Entries), report.TotalMatched)
		}
		fmt.Printf("=== Scrobble Milestones (%s) ===\n\n", headerMeta)

		if len(report.Entries) == 0 {
			if milestoneMin > 0 || milestoneMax > 0 {
				fmt.Printf("No milestones found in range %s (step: %s, total library: %s scrobbles).\n",
					formatMilestoneBoundsLabel(milestoneMin, milestoneMax),
					formatNumber(int(report.Step)),
					formatNumber(int(report.TotalScrobbles)),
				)
			} else {
				fmt.Printf("No milestones reached yet (minimum required: %s scrobbles).\n",
					formatNumber(int(report.Step)))
			}
			return nil
		}

		milestones := make([]string, len(report.Entries))
		tracks := make([]string, len(report.Entries))
		for i, e := range report.Entries {
			milestones[i] = "#" + formatNumber(int(e.Number))
			tracks[i] = e.Title
		}

		milestoneColW := calcColumnWidth(milestones, len("MILESTONE"), 16)
		playedAtColW := len("2006-01-02 15:04")
		trackColW := calcColumnWidth(tracks, len("TRACK"), 44)

		fmt.Printf("%s   %s   %s   %s\n",
			padRight("MILESTONE", milestoneColW),
			padRight("PLAYED AT", playedAtColW),
			padRight("TRACK", trackColW),
			"ARTIST",
		)
		fmt.Printf("%s   %s   %s   %s\n",
			strings.Repeat("-", milestoneColW),
			strings.Repeat("-", playedAtColW),
			strings.Repeat("-", trackColW),
			strings.Repeat("-", len("ARTIST")),
		)

		for i, e := range report.Entries {
			fmt.Printf("%s   %s   %s   %s\n",
				padRight(milestones[i], milestoneColW),
				padRight(e.PlayedAt.Format("2006-01-02 15:04"), playedAtColW),
				padRight(e.Title, trackColW),
				e.Artist,
			)
		}

		nextMilestone := ((report.TotalScrobbles / report.Step) + 1) * report.Step
		remaining := nextMilestone - report.TotalScrobbles
		fmt.Printf("\nNext milestone: #%s (%s scrobbles remaining)\n",
			formatNumber(int(nextMilestone)), formatNumber(int(remaining)))

		return nil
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

	prefix := "Top"
	if milestoneTopReverse {
		prefix = "Bottom"
	}

	headerMeta := fmt.Sprintf("Step: %s", formatNumber(int(report.Step)))
	if milestoneTopMin > 0 || milestoneTopMax > 0 {
		headerMeta += fmt.Sprintf(" | Range: %s", formatMilestoneBoundsLabel(milestoneTopMin, milestoneTopMax))
	}
	headerMeta += fmt.Sprintf(" | Milestones Evaluated: %s", formatNumber(report.TotalMilestones))

	fmt.Printf("=== %s Milestone %ss (%s) ===\n\n", prefix, targetType, headerMeta)

	if len(report.Entries) == 0 {
		if milestoneTopMin > 0 || milestoneTopMax > 0 {
			fmt.Printf("No milestones found in range %s (step: %s, total library: %s scrobbles).\n",
				formatMilestoneBoundsLabel(milestoneTopMin, milestoneTopMax),
				formatNumber(int(report.Step)),
				formatNumber(int(report.TotalScrobbles)),
			)
		} else {
			fmt.Printf("No milestones reached yet (minimum required: %s scrobbles).\n",
				formatNumber(int(report.Step)))
		}
		return nil
	}

	names := make([]string, len(report.Entries))
	for i, item := range report.Entries {
		names[i] = item.Name
	}
	colWidth := calcColumnWidth(names, 25, 42)

	for i, item := range report.Entries {
		paddedName := padRight(item.Name, colWidth)
		pct := (float64(item.Count) / float64(report.TotalMilestones)) * 100
		milestoneList := formatMilestoneNumbers(item.Milestones, 5)

		if item.Detail != "" {
			fmt.Printf(" %2d.  %s  by %s  %3d× (%4.1f%%)  [%s]\n",
				i+1,
				paddedName,
				padRight(item.Detail, 20),
				item.Count,
				pct,
				milestoneList,
			)
		} else {
			fmt.Printf(" %2d.  %s  %3d× (%4.1f%%)  [%s]\n",
				i+1,
				paddedName,
				item.Count,
				pct,
				milestoneList,
			)
		}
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

	milestoneTopCmd.PersistentFlags().Int64Var(&milestoneTopStep, "step", service.DefaultMilestoneStep, "Milestone interval to evaluate (must be a positive multiple of 100)")
	milestoneTopCmd.PersistentFlags().Int64Var(&milestoneTopMin, "min", 0, "Minimum scrobble position to include (inclusive, 0 = none)")
	milestoneTopCmd.PersistentFlags().Int64Var(&milestoneTopMax, "max", 0, "Maximum scrobble position to include (inclusive, 0 = none)")
	milestoneTopCmd.PersistentFlags().IntVarP(&milestoneTopLimit, "limit", "n", 10, "Number of ranked rows to display (0 = all)")
	milestoneTopCmd.PersistentFlags().BoolVarP(&milestoneTopReverse, "reverse", "r", false, "Sort in ascending order (fewest milestone appearances first)")

	milestoneCmd.AddCommand(milestoneTopCmd)
	milestoneTopCmd.AddCommand(milestoneTopTrackCmd)
	milestoneTopCmd.AddCommand(milestoneTopArtistCmd)

	rootCmd.AddCommand(milestoneCmd)
}
