package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/ui"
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

	fmt.Println(ui.Header("Resolve Scrobble Logs"))
	fmt.Println(ui.Muted.Render("Scanning for unlinked scrobble logs..."))

	batchIndex := 1
	onProgress := func(p model.ResolveProgress) {
		fmt.Printf("  %s Linked %s logs (Artists: %s, Tracks: %s)  %s  Remaining: %s\n",
			ui.BadgeTag(fmt.Sprintf("Batch %d", batchIndex)),
			ui.Value.Render(formatNumber(p.UpdatedLogs)),
			ui.Success.Render(fmt.Sprintf("+%d", p.NewArtists)),
			ui.Success.Render(fmt.Sprintf("+%d", p.NewTracks)),
			ui.Muted.Render("|"),
			ui.Muted.Render(formatNumber(p.Remaining)),
		)
		batchIndex++
	}

	res, err := resolverSvc.ResolveUnlinkedScrobbles(ctx, batchSize, onProgress)
	if err != nil {
		return humanizeError(err)
	}

	fmt.Println()
	if res.TotalUpdatedLogs == 0 {
		fmt.Println(ui.Empty("All scrobbles are already linked to master artists and tracks."))
	} else {
		fmt.Println(ui.Success.Render("Resolution completed successfully!"))
		fmt.Println(ui.KeyValues([]ui.KV{
			{Label: "Total Logs Linked", Value: formatNumber(res.TotalUpdatedLogs), Highlight: true},
			{Label: "Total New Artists", Value: formatNumber(res.TotalNewArtists)},
			{Label: "Total New Tracks", Value: formatNumber(res.TotalNewTracks)},
		}))
	}

	if resolveDurations {
		fmt.Println()
		fmt.Println(ui.SectionHeading("Track Durations"))
		onDurProgress := func(p model.DurationProgress) {
			prefix := ui.Muted.Render(fmt.Sprintf("[%d/%d]", p.Current, p.Total))
			if p.Found {
				sec := p.DurationMs / 1000
				fmt.Printf("  %s %s %s - %s %s\n",
					prefix,
					ui.Success.Render("✓"),
					ui.Value.Render(p.Artist),
					ui.Value.Render(p.Title),
					ui.Muted.Render(fmt.Sprintf("(%d:%02d)", sec/60, sec%60)),
				)
			} else {
				fmt.Printf("  %s %s %s - %s %s\n",
					prefix,
					ui.Muted.Render("-"),
					ui.Muted.Render(p.Artist),
					ui.Muted.Render(p.Title),
					ui.Warning.Render("(duration unavailable)"),
				)
			}
		}

		durRes, err := resolverSvc.SyncTrackDurations(ctx, onDurProgress)
		if err != nil {
			return humanizeError(err)
		}

		fmt.Println()
		if durRes.Processed == 0 {
			fmt.Println(ui.Empty("All tracks in the database already have duration metadata."))
		} else {
			fmt.Println(ui.Success.Render("Duration sync completed!"))
			fmt.Println(ui.KeyValues([]ui.KV{
				{Label: "Durations Updated", Value: fmt.Sprintf("%s tracks", formatNumber(durRes.Updated)), Highlight: durRes.Updated > 0},
				{Label: "Unavailable", Value: fmt.Sprintf("%s tracks (will use 3.5m fallback)", formatNumber(durRes.NotFound))},
			}))
		}
	}

	return nil
}
