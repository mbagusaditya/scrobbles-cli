package cmd

import (
	"fmt"
	"strings"
	"time"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/service"
	"github.com/mbagusaditya/scrobbles-cli/internal/ui"
	"github.com/spf13/cobra"
)

var (
	dedupeWindowStr string
	dedupeApply     bool
	dedupeRemote    bool
	dedupeLimit     int
)

var dedupeCmd = &cobra.Command{
	Use:   "dedupe",
	Short: "Detect and remove duplicate scrobble logs across aliases or provider drift",
	Long: `Scan scrobble_logs for duplicate plays caused by track title aliases or
cross-provider timestamp drift (e.g., ListenBrainz vs. teal.fm).

Runs in safe dry-run mode by default. Pass --apply to permanently delete duplicates.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		window, err := time.ParseDuration(strings.TrimSpace(dedupeWindowStr))
		if err != nil {
			return fmt.Errorf("invalid --window duration %q (examples: 0s, 15s, 30s, 2m): %w", dedupeWindowStr, err)
		}
		if window < 0 {
			return fmt.Errorf("--window must be >= 0s")
		}
		if dedupeLimit < 0 {
			return fmt.Errorf("--limit must be >= 0")
		}

		var svc *service.DedupeService
		targetLabel := "local SQLite"
		if dedupeRemote {
			targetLabel = "Turso Cloud"
			svc, err = app.RemoteDedupeService()
		} else {
			svc, err = app.DedupeService()
		}
		if err != nil {
			return err
		}

		res, err := svc.Run(cmd.Context(), model.DedupeOptions{
			Window: window,
			Apply:  dedupeApply,
		})
		if err != nil {
			return err
		}

		modeLabel := "DRY-RUN (no changes written)"
		if res.Applied {
			modeLabel = "APPLIED"
		}

		fmt.Println(ui.Header(fmt.Sprintf("Scrobble Deduplication (%s | %s)", modeLabel, targetLabel)))

		rows := []ui.KV{
			{Label: "Window Tolerance", Value: res.Window.String()},
			{Label: "Scanned Rows", Value: formatNumber(res.TotalScanned)},
			{Label: "Duplicate Groups", Value: formatNumber(len(res.Clusters))},
			{Label: "Duplicate Rows", Value: formatNumber(res.DuplicateCount), Highlight: res.DuplicateCount > 0},
		}
		if res.Applied {
			rows = append(rows, ui.KV{Label: "Deleted Rows", Value: formatNumber(res.DeletedCount), Highlight: res.DeletedCount > 0})
		}
		fmt.Println(ui.KeyValues(rows))

		if len(res.Clusters) == 0 {
			fmt.Println()
			fmt.Println(ui.Empty("No duplicate scrobbles found."))
			return nil
		}

		displayCount := len(res.Clusters)
		if dedupeLimit > 0 && displayCount > dedupeLimit {
			displayCount = dedupeLimit
		}

		fmt.Println()
		fmt.Println(ui.SectionHeading(fmt.Sprintf("Showing %d of %d duplicate groups", displayCount, len(res.Clusters))))
		for i := range displayCount {
			c := res.Clusters[i]
			keptTime := time.Unix(c.Kept.PlayedAt, 0).Local().Format("2006-01-02 15:04:05")
			fmt.Printf("%s %s %s %s\n",
				ui.Muted.Render(fmt.Sprintf("[%d]", i+1)),
				ui.Value.Render(c.Artist),
				ui.Muted.Render("—"),
				ui.Highlight.Render(c.CanonicalTitle),
			)
			fmt.Printf("    %s %s %s raw=%q %s\n",
				ui.Success.Render("KEEP  :"),
				ui.Value.Render(keptTime),
				ui.Muted.Render("|"),
				c.Kept.RawTitle,
				ui.Muted.Render(fmt.Sprintf("(id: %s)", shortID(c.Kept.ID))),
			)
			for _, dup := range c.Duplicates {
				dupTime := time.Unix(dup.PlayedAt, 0).Local().Format("2006-01-02 15:04:05")
				delta := dup.PlayedAt - c.Kept.PlayedAt
				fmt.Printf("    %s %s %s %s raw=%q %s\n",
					ui.Error.Render("REMOVE:"),
					ui.Value.Render(dupTime),
					ui.Warning.Render(fmt.Sprintf("(%+ds)", delta)),
					ui.Muted.Render("|"),
					dup.RawTitle,
					ui.Muted.Render(fmt.Sprintf("(id: %s)", shortID(dup.ID))),
				)
			}
		}

		if !res.Applied {
			fmt.Println()
			fmt.Println(ui.Tip(fmt.Sprintf("Run `scrobbles dedupe --window %s --apply` to delete %s duplicate rows.",
				res.Window, formatNumber(res.DuplicateCount))))
		}

		return nil
	},
}

func shortID(id string) string {
	if len(id) <= 8 {
		return id
	}
	return id[:8]
}

func init() {
	dedupeCmd.Flags().StringVar(&dedupeWindowStr, "window", service.DefaultDedupeWindow.String(), "Max time difference between plays to treat as duplicate (e.g., 0s, 15s, 30s)")
	dedupeCmd.Flags().BoolVar(&dedupeApply, "apply", false, "Delete detected duplicate rows (default is dry-run)")
	dedupeCmd.Flags().BoolVar(&dedupeRemote, "remote", false, "Run deduplication directly against Turso Cloud instead of local SQLite")
	dedupeCmd.Flags().IntVarP(&dedupeLimit, "limit", "n", 25, "Max duplicate groups to preview in output (0 for all)")
	rootCmd.AddCommand(dedupeCmd)
}
