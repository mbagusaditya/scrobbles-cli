package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
)

var (
	resolveBatchSize int
	resolveDurations bool
)

var resolveCmd = &cobra.Command{
	Use:   "resolve",
	Short: "Link raw scrobble_logs to master artists and tracks tables",
	Long: `Scan unlinked raw scrobbles (track_id IS NULL), automatically populate
master artists and tracks records, and link their IDs back to the logs.
Use --durations (-d) to enrich missing track durations from the metadata catalog.`,
	RunE: runResolve,
}

func init() {
	rootCmd.AddCommand(resolveCmd)

	resolveCmd.Flags().IntVarP(&resolveBatchSize, "batch-size", "b", 500, "Unique track combinations processed per transaction batch (default 500, max 5000)")
	resolveCmd.Flags().BoolVarP(&resolveDurations, "durations", "d", false, "Fetch missing track durations from the metadata catalog")
}

func runResolve(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()
	batchSize := normalizeLimit(resolveBatchSize, 500, 5000)

	resolverSvc, err := app.ResolverService()
	if err != nil {
		return humanizeError(err)
	}

	fmt.Println("Scanning for unlinked scrobble logs...")

	batchIndex := 1
	onProgress := func(p model.ResolveProgress) {
		fmt.Printf("[Batch %d] Linked %d logs (New Artists: +%d, New Tracks: +%d) | Remaining: %d\n",
			batchIndex, p.UpdatedLogs, p.NewArtists, p.NewTracks, p.Remaining)
		batchIndex++
	}

	res, err := resolverSvc.ResolveUnlinkedScrobbles(ctx, batchSize, onProgress)
	if err != nil {
		return humanizeError(err)
	}

	if res.TotalUpdatedLogs == 0 {
		fmt.Println("All scrobbles are already linked to master artists and tracks.")
	} else {
		fmt.Println("\nResolution completed successfully!")
		fmt.Printf("Total Logs Linked   : %s\n", formatNumber(res.TotalUpdatedLogs))
		fmt.Printf("Total New Artists   : %s\n", formatNumber(res.TotalNewArtists))
		fmt.Printf("Total New Tracks    : %s\n", formatNumber(res.TotalNewTracks))
	}

	if resolveDurations {
		fmt.Println("\nFetching missing track durations from metadata catalog...")
		onDurProgress := func(p model.DurationProgress) {
			if p.Found {
				sec := p.DurationMs / 1000
				fmt.Printf("[%d/%d] ✓ %s - %s (%d:%02d)\n", p.Current, p.Total, p.Artist, p.Title, sec/60, sec%60)
			} else {
				fmt.Printf("[%d/%d] - %s - %s (duration unavailable)\n", p.Current, p.Total, p.Artist, p.Title)
			}
		}

		durRes, err := resolverSvc.SyncTrackDurations(ctx, onDurProgress)
		if err != nil {
			return humanizeError(err)
		}

		if durRes.Processed == 0 {
			fmt.Println("All tracks in the database already have duration metadata.")
		} else {
			fmt.Println("\nDuration sync completed!")
			fmt.Printf("Durations Updated   : %s tracks\n", formatNumber(durRes.Updated))
			fmt.Printf("Unavailable         : %s tracks (will use 3.5m fallback)\n", formatNumber(durRes.NotFound))
		}
	}

	return nil
}
