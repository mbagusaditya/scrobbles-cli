package cmd

import (
	"fmt"
	"strings"

	"github.com/mbagusaditya/scrobbles-cli/internal/service"
	"github.com/spf13/cobra"
)

var (
	milestoneStep int64
	milestoneAt   int64
)

var milestoneCmd = &cobra.Command{
	Use:   "milestone",
	Short: "Show which tracks were played at chronological scrobble milestones",
	Long: `Inspect chronological scrobble milestones across your listening history.
By default, lists every milestone in increments of --step (must be a multiple of 100),
or looks up a single exact scrobble position with --at.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if milestoneAt > 0 && cmd.Flags().Changed("step") {
			return fmt.Errorf("--step and --at cannot be used together")
		}
		if milestoneAt == 0 && (milestoneStep <= 0 || milestoneStep%100 != 0) {
			return fmt.Errorf("--step must be a positive multiple of 100 (e.g., 100, 500, 1000)")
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

		report, err := svc.GetMilestones(ctx, milestoneStep)
		if err != nil {
			return err
		}

		fmt.Printf("=== Scrobble Milestones (Step: %s | Total: %s) ===\n\n",
			formatNumber(int(report.Step)), formatNumber(int(report.TotalScrobbles)))

		if len(report.Entries) == 0 {
			fmt.Printf("No milestones reached yet (minimum required: %s scrobbles).\n",
				formatNumber(int(report.Step)))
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

func init() {
	milestoneCmd.Flags().Int64Var(&milestoneStep, "step", service.DefaultMilestoneStep, "Milestone interval (must be a positive multiple of 100)")
	milestoneCmd.Flags().Int64Var(&milestoneAt, "at", 0, "Inspect the exact N-th chronological scrobble (1-based)")
	rootCmd.AddCommand(milestoneCmd)
}
