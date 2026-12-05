package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
)

var (
	dbSyncFull      bool
	dbSyncBackfill  bool
	dbSyncBatchSize int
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
	Short: "Upload scrobbles from local SQLite to Turso Cloud",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runDBTransfer(cmd, model.DirectionPush)
	},
}

var dbPullCmd = &cobra.Command{
	Use:   "pull",
	Short: "Pull scrobbles from Turso Cloud into local SQLite",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runDBTransfer(cmd, model.DirectionPull)
	},
}

var dbStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Compare entity counts between local SQLite and Turso Cloud",
	RunE:  runDBStatus,
}

func init() {
	rootCmd.AddCommand(dbCmd)
	dbCmd.AddCommand(dbPushCmd)
	dbCmd.AddCommand(dbPullCmd)
	dbCmd.AddCommand(dbStatusCmd)

	dbCmd.PersistentFlags().BoolVar(&dbSyncFull, "full", false, "Sync full history without incremental watermark")
	dbCmd.PersistentFlags().BoolVar(&dbSyncBackfill, "backfill", false, "Diff fingerprints across all dates and transfer only missing records")
	dbCmd.PersistentFlags().IntVarP(&dbSyncBatchSize, "batch-size", "b", 500, "Rows per transaction batch (default 500, max 5000)")
}

func runDBTransfer(cmd *cobra.Command, dir model.ReplicaDirection) error {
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
	if dbSyncFull {
		modeLabel = "Full Sync"
	} else if dbSyncBackfill {
		modeLabel = "Backfill (Fingerprint Diff)"
	}

	if dir == model.DirectionPush {
		fmt.Printf("Starting PUSH (Local SQLite -> Turso Cloud) [%s]...\n\n", modeLabel)
	} else {
		fmt.Printf("Starting PULL (Turso Cloud -> Local SQLite) [%s]...\n\n", modeLabel)
	}

	onProgress := func(p model.ReplicaProgress) {
		if p.Stage == "fingerprints" {
			fmt.Printf("  [fingerprints] %s missing records detected out of %s source entries\n",
				formatNumber(p.Processed), formatNumber(p.Total))
			return
		}
		fmt.Printf("  [%s] %s / %s rows processed\n",
			p.Stage, formatNumber(p.Processed), formatNumber(p.Total))
	}

	opts := model.ReplicaOptions{
		Full:      dbSyncFull,
		Backfill:  dbSyncBackfill,
		BatchSize: batchSize,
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

	fmt.Printf("\n%s synchronization completed in %s!\n", dir, res.Duration.Round(1000000))
	if dbSyncBackfill {
		fmt.Printf("Missing Found : %s\n", formatNumber(res.MissingDetected))
	}
	fmt.Printf("Artists       : %s processed (%s new)\n", formatNumber(res.ArtistsProcessed), formatNumber(res.ArtistsInserted))
	fmt.Printf("Tracks        : %s processed (%s new)\n", formatNumber(res.TracksProcessed), formatNumber(res.TracksInserted))
	fmt.Printf("Scrobble Logs : %s processed (%s synced)\n", formatNumber(res.LogsProcessed), formatNumber(res.LogsInserted))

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

	fmt.Println("=== Database Replication Status ===")
	fmt.Printf("Local Path    : %s\n\n", cfg.LocalDBPath)

	fmt.Printf("%-15s | %-15s | %-15s\n", "Metric", "Local SQLite", "Turso Cloud")
	fmt.Println("---------------------------------------------------")
	fmt.Printf("%-15s | %-15s | %-15s\n", "Artists", formatNumber(local.ArtistsCount), formatNumber(remote.ArtistsCount))
	fmt.Printf("%-15s | %-15s | %-15s\n", "Tracks", formatNumber(local.TracksCount), formatNumber(remote.TracksCount))
	fmt.Printf("%-15s | %-15s | %-15s\n", "Scrobble Logs", formatNumber(local.LogsCount), formatNumber(remote.LogsCount))
	fmt.Printf("%-15s | %-15s | %-15s\n", "Latest Scrobble", localLatest, remoteLatest)

	return nil
}
