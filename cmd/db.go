package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/ui"
)

var (
	dbSyncFull             bool
	dbSyncBackfill         bool
	dbSyncAliasesOnly      bool
	dbSyncBatchSize        int
	dbPushWithoutDurations bool
	dbPullWithDurations    bool
)

var dbCmd = &cobra.Command{
	Use:   "db [push|pull|status]",
	Short: "Manage explicit replication between local SQLite and Turso Cloud",
	Long: `Explicitly synchronize data between the local SQLite database and Turso Cloud.
Daily commands (sync, resolve, stats, top, etc.) run 100% against local SQLite.
Use 'db push' to upload local changes to Turso, or 'db pull' to fetch records from Turso.`,
}

var dbPushCmd = &cobra.Command{
	Use:   "push",
	Short: "Upload scrobbles and alias rules from local SQLite to Turso Cloud",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runDBTransfer(cmd, model.DirectionPush)
	},
}

var dbPullCmd = &cobra.Command{
	Use:   "pull",
	Short: "Pull scrobbles and alias rules from Turso Cloud into local SQLite",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runDBTransfer(cmd, model.DirectionPull)
	},
}

var dbStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Compare entity and alias counts between local SQLite and Turso Cloud",
	RunE:  runDBStatus,
}

func init() {
	rootCmd.AddCommand(dbCmd)
	dbCmd.AddCommand(dbPushCmd)
	dbCmd.AddCommand(dbPullCmd)
	dbCmd.AddCommand(dbStatusCmd)

	for _, sub := range []*cobra.Command{dbPushCmd, dbPullCmd} {
		sub.Flags().BoolVar(&dbSyncFull, "full", false, "Sync full history without incremental watermark")
		sub.Flags().BoolVar(&dbSyncBackfill, "backfill", false, "Diff fingerprints across all dates and transfer only missing records")
		sub.Flags().BoolVar(&dbSyncAliasesOnly, "aliases-only", false, "Sync only artist_aliases and track_aliases without touching scrobble_logs")
		sub.Flags().IntVarP(&dbSyncBatchSize, "batch-size", "b", 500, "Rows per transaction batch (default 500, max 5000)")
	}
	dbPushCmd.Flags().BoolVar(&dbPushWithoutDurations, "without-durations", false, "Do not overwrite duration_ms on Turso Cloud")
	dbPullCmd.Flags().BoolVar(&dbPullWithDurations, "with-durations", false, "Overwrite local duration_ms from Turso Cloud")
}

func runDBTransfer(cmd *cobra.Command, dir model.ReplicaDirection) error {
	if dbSyncAliasesOnly && (dbSyncFull || dbSyncBackfill) {
		return fmt.Errorf("--aliases-only cannot be combined with --full or --backfill")
	}
	if dbSyncFull && dbSyncBackfill {
		return fmt.Errorf("--full and --backfill cannot be used together")
	}

	ctx := cmd.Context()
	batchSize := normalizeLimit(dbSyncBatchSize, 500, 5000)

	replicaSvc, err := app.ReplicaService()
	if err != nil {
		return humanizeError(err)
	}

	modeLabel := "Incremental"
	if dbSyncAliasesOnly {
		modeLabel = "Aliases Only"
	} else if dbSyncFull {
		modeLabel = "Full Sync"
	} else if dbSyncBackfill {
		modeLabel = "Backfill (Fingerprint Diff)"
	}

	if dir == model.DirectionPush {
		fmt.Println(ui.Header("PUSH: Local SQLite -> Turso Cloud"))
	} else {
		fmt.Println(ui.Header("PULL: Turso Cloud -> Local SQLite"))
	}
	fmt.Println(ui.StatusLine("Mode", modeLabel, ui.StatusNeutral))
	fmt.Println()

	onProgress := func(p model.ReplicaProgress) {
		stage := ui.BadgeTag(p.Stage)
		if p.Stage == "fingerprints" {
			fmt.Printf("  %s %s missing records detected out of %s source entries\n",
				stage,
				ui.Highlight.Render(formatNumber(p.Processed)),
				ui.Muted.Render(formatNumber(p.Total)),
			)
			return
		}
		fmt.Printf("  %s %s / %s rows processed\n",
			stage,
			ui.Value.Render(formatNumber(p.Processed)),
			ui.Muted.Render(formatNumber(p.Total)),
		)
	}

	opts := model.ReplicaOptions{
		Full:             dbSyncFull,
		Backfill:         dbSyncBackfill,
		AliasesOnly:      dbSyncAliasesOnly,
		BatchSize:        batchSize,
		WithoutDurations: dbPushWithoutDurations,
		WithDurations:    dbPullWithDurations,
	}

	var res *model.ReplicaResult
	if dir == model.DirectionPush {
		res, err = replicaSvc.Push(ctx, opts, onProgress)
	} else {
		res, err = replicaSvc.Pull(ctx, opts, onProgress)
	}
	if err != nil {
		return humanizeError(err)
	}

	fmt.Println()
	fmt.Println(ui.Success.Render(fmt.Sprintf("%s synchronization completed in %s!", dir, res.Duration.Round(1000000))))
	fmt.Println()

	rows := make([]ui.KV, 0, 6)
	if !dbSyncAliasesOnly && dbSyncBackfill {
		rows = append(rows, ui.KV{
			Label:     "Missing Found",
			Value:     formatNumber(res.MissingDetected),
			Highlight: res.MissingDetected > 0,
		})
	}
	rows = append(rows,
		ui.KV{
			Label: "Artist Aliases",
			Value: fmt.Sprintf("%s processed (%s synced)", formatNumber(res.ArtistAliasesProcessed), formatNumber(res.ArtistAliasesSynced)),
		},
		ui.KV{
			Label: "Track Aliases",
			Value: fmt.Sprintf("%s processed (%s synced)", formatNumber(res.TrackAliasesProcessed), formatNumber(res.TrackAliasesSynced)),
		},
	)
	if !dbSyncAliasesOnly {
		rows = append(rows,
			ui.KV{
				Label: "Artists",
				Value: fmt.Sprintf("%s processed (%s new)", formatNumber(res.ArtistsProcessed), formatNumber(res.ArtistsInserted)),
			},
			ui.KV{
				Label: "Tracks",
				Value: fmt.Sprintf("%s processed (%s new)", formatNumber(res.TracksProcessed), formatNumber(res.TracksInserted)),
			},
			ui.KV{
				Label:     "Scrobble Logs",
				Value:     fmt.Sprintf("%s processed (%s synced)", formatNumber(res.LogsProcessed), formatNumber(res.LogsInserted)),
				Highlight: res.LogsInserted > 0,
			},
		)
	}
	fmt.Println(ui.KeyValues(rows))

	if !dbSyncAliasesOnly && dir == model.DirectionPull && res.DurationsSkipped > 0 {
		fmt.Println()
		fmt.Println(ui.Tip(fmt.Sprintf(
			"Info: %s track(s) in Turso have duration values not applied locally. Re-run with --with-durations to sync them.",
			formatNumber(res.DurationsSkipped),
		)))
	}

	return nil
}

func runDBStatus(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()

	cfg, err := app.Config()
	if err != nil {
		return humanizeError(err)
	}

	replicaSvc, err := app.ReplicaService()
	if err != nil {
		return humanizeError(err)
	}

	local, remote, err := replicaSvc.InspectDatabases(ctx)
	if err != nil {
		return humanizeError(err)
	}

	localLatest := "-"
	if !local.LatestPlayed.IsZero() {
		localLatest = local.LatestPlayed.Format("2006-01-02 15:04:05")
	}

	remoteLatest := "-"
	if !remote.LatestPlayed.IsZero() {
		remoteLatest = remote.LatestPlayed.Format("2006-01-02 15:04:05")
	}

	fmt.Println(ui.Header("Database Replication Status"))
	fmt.Println(ui.StatusLine("Local Path", cfg.LocalDBPath, ui.StatusNeutral))
	fmt.Println()

	tbl := ui.NewTable(
		ui.Column{Header: "Metric", Align: ui.AlignLeft},
		ui.Column{Header: "Local SQLite", Align: ui.AlignRight},
		ui.Column{Header: "Turso Cloud", Align: ui.AlignRight},
	)
	tbl.AddRow("Artists", formatNumber(local.ArtistsCount), formatNumber(remote.ArtistsCount))
	tbl.AddRow("Tracks", formatNumber(local.TracksCount), formatNumber(remote.TracksCount))
	tbl.AddRow("Scrobble Logs", formatNumber(local.LogsCount), formatNumber(remote.LogsCount))
	tbl.AddRow("Artist Aliases", formatNumber(local.ArtistAliasesCount), formatNumber(remote.ArtistAliasesCount))
	tbl.AddRow("Track Aliases", formatNumber(local.TrackAliasesCount), formatNumber(remote.TrackAliasesCount))
	tbl.AddRow("Latest Scrobble", localLatest, remoteLatest)

	fmt.Println(tbl.String())
	return nil
}
