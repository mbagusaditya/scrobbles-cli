package cmd

import (
	"fmt"
	"strings"
	"time"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/service"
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

		fmt.Printf("=== Scrobble Deduplication (%s | Target: %s) ===\n\n", modeLabel, targetLabel)
		fmt.Printf("Window Tolerance : %s\n", res.Window)
		fmt.Printf("Scanned Rows     : %s\n", formatNumber(res.TotalScanned))
		fmt.Printf("Duplicate Groups : %s\n", formatNumber(len(res.Clusters)))
		fmt.Printf("Duplicate Rows   : %s\n", formatNumber(res.DuplicateCount))
		if res.Applied {
			fmt.Printf("Deleted Rows     : %s\n", formatNumber(res.DeletedCount))
		}

		if len(res.Clusters) == 0 {
			fmt.Println("\nNo duplicate scrobbles found.")
			return nil
		}

		displayCount := len(res.Clusters)
		if dedupeLimit > 0 && displayCount > dedupeLimit {
			displayCount = dedupeLimit
		}

		fmt.Printf("\nShowing %d of %d duplicate groups:\n\n", displayCount, len(res.Clusters))
		for i := 0; i < displayCount; i++ {
			c := res.Clusters[i]
			keptTime := time.Unix(c.Kept.PlayedAt, 0).Local().Format("2006-01-02 15:04:05")
			fmt.Printf("[%d] %s — %s\n", i+1, c.Artist, c.CanonicalTitle)
			fmt.Printf("    KEEP   : %s | raw=%q (id: %s)\n", keptTime, c.Kept.RawTitle, shortID(c.Kept.ID))
			for _, dup := range c.Duplicates {
				dupTime := time.Unix(dup.PlayedAt, 0).Local().Format("2006-01-02 15:04:05")
				delta := dup.PlayedAt - c.Kept.PlayedAt
				fmt.Printf("    REMOVE : %s (%+ds) | raw=%q (id: %s)\n", dupTime, delta, dup.RawTitle, shortID(dup.ID))
			}
		}

		if !res.Applied {
			fmt.Printf("\nRun `scrobbles dedupe --window %s --apply` to delete %s duplicate rows.\n",
				res.Window, formatNumber(res.DuplicateCount))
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
	dedupeCmd.Flags().IntVar(&dedupeLimit, "limit", 25, "Max duplicate groups to preview in output (0 for all)")
	rootCmd.AddCommand(dedupeCmd)
}
