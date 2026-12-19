package cmd

import (
	"bufio"
	"fmt"
	"math/rand/v2"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/ui"
)

var (
	resetApply       bool
	resetWithAliases bool
)

var resetCmd = &cobra.Command{
	Use:   "reset <local|turso>",
	Short: "Safely wipe listening data from either local SQLite or Turso Cloud",
	Long: `Deletes scrobble_logs, tracks, and artists from a single chosen target
while preserving schema structure, indexes, and alias rules by default.

Pass --with-aliases to also delete artist_aliases and track_aliases.
Runs in safe dry-run mode by default. Pass --apply to execute with a
mandatory 2-layer interactive confirmation (no -y bypass).`,
}

var resetLocalCmd = &cobra.Command{
	Use:   "local",
	Short: "Wipe data from the local SQLite database (creates .pre-reset.bak first)",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runReset(cmd, model.ResetTargetLocal)
	},
}

var resetTursoCmd = &cobra.Command{
	Use:   "turso",
	Short: "Wipe data from the remote Turso Cloud database",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runReset(cmd, model.ResetTargetTurso)
	},
}

func init() {
	rootCmd.AddCommand(resetCmd)
	resetCmd.AddCommand(resetLocalCmd)
	resetCmd.AddCommand(resetTursoCmd)

	resetCmd.PersistentFlags().BoolVar(&resetApply, "apply", false, "Execute the wipe after mandatory 2-layer interactive confirmation")
	resetCmd.PersistentFlags().BoolVar(&resetWithAliases, "with-aliases", false, "Also delete artist_aliases and track_aliases")
}

func runReset(cmd *cobra.Command, target model.ResetTarget) error {
	ctx := cmd.Context()
	cfg, err := app.Config()
	if err != nil {
		return humanizeError(err)
	}

	var resetSvc interface {
		Inspect(ctx interface{ Done() <-chan struct{} }, target model.ResetTarget) (*model.ResetReport, error)
	}
	_ = resetSvc

	svc, err := app.ResetService(target)
	if err != nil {
		return humanizeError(err)
	}

	opts := model.ResetOptions{
		Target:      target,
		Apply:       resetApply,
		WithAliases: resetWithAliases,
	}

	report, err := svc.Inspect(ctx, target)
	if err != nil {
		return humanizeError(err)
	}

	targetUpper := strings.ToUpper(string(target))
	fmt.Println(ui.Header(fmt.Sprintf("Reset Database: %s", targetUpper)))

	if target == model.ResetTargetLocal {
		fmt.Println(ui.StatusLine("Target", cfg.LocalDBPath, ui.StatusNeutral))
	} else {
		fmt.Println(ui.StatusLine("Target", "Turso Cloud (remote)", ui.StatusWarning))
	}
	fmt.Println()

	renderResetBlastRadius(report.Before, opts.WithAliases)

	totalToDelete := report.Before.TotalToDelete(opts.WithAliases)
	if totalToDelete == 0 {
		fmt.Println()
		fmt.Println(ui.Empty(fmt.Sprintf("Nothing to delete in %s.", targetUpper)))
		return nil
	}

	if !opts.Apply {
		fmt.Println()
		fmt.Println(ui.Tip(fmt.Sprintf(
			"Dry run: %s row(s) would be deleted in %s. Re-run with --apply to proceed.",
			formatNumber(int(totalToDelete)),
			targetUpper,
		)))
		return nil
	}

	if !isStdinTTY() {
		return fmt.Errorf("reset --apply requires an interactive terminal (TTY); refusing non-interactive execution")
	}

	reader := bufio.NewReader(os.Stdin)

	// Layer 1: explicit y/N prompt
	fmt.Printf("\n%s Are you sure you want to delete all data in %s? (y/N): ",
		ui.Warning.Render("[1/2]"),
		ui.Error.Render(targetUpper),
	)
	line1, err := reader.ReadString('\n')
	if err != nil && len(line1) == 0 {
		fmt.Println(ui.Muted.Render("Aborted. No records were deleted."))
		return nil
	}
	ans := strings.ToLower(strings.TrimSpace(line1))
	if ans != "y" && ans != "yes" {
		fmt.Println(ui.Muted.Render("Aborted. No records were deleted."))
		return nil
	}

	// Layer 2: exact, case-sensitive human-readable random phrase
	phrase := pickResetPhrase(target, opts.WithAliases)
	fmt.Printf("\n%s Type the following phrase exactly to confirm:\n      %s\n> ",
		ui.Warning.Render("[2/2]"),
		ui.Highlight.Render(fmt.Sprintf("%q", phrase)),
	)
	line2, err := reader.ReadString('\n')
	if err != nil && len(line2) == 0 {
		fmt.Println(ui.Muted.Render("Aborted. No records were deleted."))
		return nil
	}
	if strings.TrimSpace(line2) != phrase {
		fmt.Println(ui.Error.Render("Confirmation phrase did not match. Aborted — no records were deleted."))
		return nil
	}

	backupPath := ""
	if target == model.ResetTargetLocal {
		backupPath = cfg.LocalDBPath + ".pre-reset.bak"
	}

	applied, err := svc.Apply(ctx, opts, backupPath)
	if err != nil {
		return humanizeError(err)
	}

	fmt.Println()
	if applied.BackupPath != "" {
		fmt.Println(ui.StatusLine("Backup", applied.BackupPath, ui.StatusSuccess))
	}
	fmt.Println(ui.Success.Render(fmt.Sprintf(
		"Reset %s completed: %s row(s) deleted.",
		targetUpper,
		formatNumber(int(applied.Deleted.TotalToDelete(opts.WithAliases))),
	)))

	if !opts.WithAliases {
		fmt.Println(ui.Muted.Render("Alias rules (artist_aliases, track_aliases) and schema metadata were preserved."))
	}
	if target == model.ResetTargetTurso {
		fmt.Println(ui.Tip("Run 'scrobbles db push' to repopulate Turso Cloud 1:1 from your local database."))
	} else {
		fmt.Println(ui.Tip("Local database has been vacuumed. Run 'scrobbles sync' to rebuild history from scratch."))
	}
	return nil
}

func renderResetBlastRadius(counts model.ResetCounts, withAliases bool) {
	fmt.Println(ui.SectionHeading("Records to be permanently deleted"))
	delRows := []ui.KV{
		{Label: "scrobble_logs", Value: fmt.Sprintf("%s rows", formatNumber(int(counts.ScrobbleLogs))), Highlight: counts.ScrobbleLogs > 0},
		{Label: "tracks", Value: fmt.Sprintf("%s rows", formatNumber(int(counts.Tracks)))},
		{Label: "artists", Value: fmt.Sprintf("%s rows", formatNumber(int(counts.Artists)))},
	}
	if withAliases {
		delRows = append(delRows,
			ui.KV{Label: "track_aliases", Value: fmt.Sprintf("%s rows", formatNumber(int(counts.TrackAliases)))},
			ui.KV{Label: "artist_aliases", Value: fmt.Sprintf("%s rows", formatNumber(int(counts.ArtistAliases)))},
		)
	}
	fmt.Println(ui.KeyValues(delRows))

	if !withAliases {
		fmt.Println()
		fmt.Println(ui.SectionHeading("Preserved"))
		keepRows := []ui.KV{
			{Label: "track_aliases", Value: fmt.Sprintf("%s rows (use --with-aliases to delete)", formatNumber(int(counts.TrackAliases)))},
			{Label: "artist_aliases", Value: fmt.Sprintf("%s rows (use --with-aliases to delete)", formatNumber(int(counts.ArtistAliases)))},
		}
		fmt.Println(ui.KeyValues(keepRows))
	}
}

func isStdinTTY() bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

func pickResetPhrase(target model.ResetTarget, withAliases bool) string {
	var pool []string
	switch {
	case target == model.ResetTargetLocal && withAliases:
		pool = []string{
			"wipe local data and aliases",
			"reset local archive and aliases",
			"clear local history and aliases",
		}
	case target == model.ResetTargetLocal:
		pool = []string{
			"wipe local history now",
			"clear local scrobble archive",
			"reset local data permanently",
		}
	case target == model.ResetTargetTurso && withAliases:
		pool = []string{
			"wipe turso data and aliases",
			"reset turso archive and aliases",
			"clear remote turso and aliases",
		}
	default:
		pool = []string{
			"wipe turso cloud now",
			"clear remote turso archive",
			"reset turso data permanently",
		}
	}
	return pool[rand.IntN(len(pool))]
}
