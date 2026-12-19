package cmd

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/ui"
)

var (
	dbPruneApply       bool
	dbPruneYes         bool
	dbPruneTracksOnly  bool
	dbPruneArtistsOnly bool
)

var dbPruneCmd = &cobra.Command{
	Use:   "prune",
	Short: "Detect and remove orphan 0-play tracks and empty artists from local SQLite",
	Long: `Scans the local SQLite database for unreferenced master records left behind
after alias merges or migrations:
  - Orphan tracks  : rows in tracks with 0 entries in scrobble_logs
  - Orphan artists : rows in artists with no remaining active tracks

Runs in safe dry-run mode by default. Pass --apply to delete detected records.`,
	RunE: runDBPrune,
}

func init() {
	dbCmd.AddCommand(dbPruneCmd)

	dbPruneCmd.Flags().BoolVar(&dbPruneApply, "apply", false, "Delete detected orphan records in a single transaction")
	dbPruneCmd.Flags().BoolVarP(&dbPruneYes, "yes", "y", false, "Skip confirmation prompt when used with --apply")
	dbPruneCmd.Flags().BoolVar(&dbPruneTracksOnly, "tracks-only", false, "Only inspect/prune orphan tracks")
	dbPruneCmd.Flags().BoolVar(&dbPruneArtistsOnly, "artists-only", false, "Only inspect/prune orphan artists with zero tracks")
}

func runDBPrune(cmd *cobra.Command, args []string) error {
	if dbPruneTracksOnly && dbPruneArtistsOnly {
		return fmt.Errorf("--tracks-only and --artists-only cannot be used together")
	}

	ctx := cmd.Context()
	pruneSvc, err := app.PruneService()
	if err != nil {
		return humanizeError(err)
	}

	opts := model.PruneOptions{
		Apply:       dbPruneApply,
		TracksOnly:  dbPruneTracksOnly,
		ArtistsOnly: dbPruneArtistsOnly,
	}

	report, err := pruneSvc.Inspect(ctx, opts)
	if err != nil {
		return humanizeError(err)
	}

	fmt.Println(ui.Header("Prune Orphan Records"))

	if report.Total() == 0 {
		fmt.Println(ui.Empty("No orphan records found."))
		return nil
	}

	renderPrunePreview(report, opts)

	if !opts.Apply {
		fmt.Println()
		fmt.Println(ui.Tip(fmt.Sprintf(
			"Dry run: %s track(s) and %s artist(s) would be removed. Re-run with --apply to delete them.",
			formatNumber(len(report.Tracks)),
			formatNumber(len(report.Artists)),
		)))
		return nil
	}

	if !dbPruneYes {
		confirmed, err := confirmPrune(len(report.Tracks), len(report.Artists))
		if err != nil {
			return humanizeError(err)
		}
		if !confirmed {
			fmt.Println(ui.Muted.Render("Aborted. No records were deleted."))
			return nil
		}
	}

	applied, err := pruneSvc.Apply(ctx, opts)
	if err != nil {
		return humanizeError(err)
	}

	fmt.Println()
	fmt.Println(ui.Success.Render(fmt.Sprintf(
		"Removed %s orphan track(s) and %s orphan artist(s).",
		formatNumber(int(applied.DeletedTracks)),
		formatNumber(int(applied.DeletedArtists)),
	)))
	fmt.Println(ui.Tip("Local deletions do not automatically remove orphan rows on Turso Cloud (db push is insert-only)."))
	return nil
}

func renderPrunePreview(report *model.PruneReport, opts model.PruneOptions) {
	if !opts.ArtistsOnly && len(report.Tracks) > 0 {
		fmt.Println(ui.SectionHeading(fmt.Sprintf("Orphan Tracks (0 plays) · %s", formatNumber(len(report.Tracks)))))
		tbl := ui.NewTable(
			ui.Column{Header: "#", Align: ui.AlignRight},
			ui.Column{Header: "Artist", Align: ui.AlignLeft},
			ui.Column{Header: "Title", Align: ui.AlignLeft},
		)
		for i, t := range report.Tracks {
			tbl.AddRow(strconv.Itoa(i+1), t.ArtistName, t.Title)
		}
		fmt.Println(tbl.String())
		fmt.Println()
	}

	if !opts.TracksOnly && len(report.Artists) > 0 {
		label := "Orphan Artists (no active tracks)"
		if opts.ArtistsOnly {
			label = "Orphan Artists (0 tracks)"
		}
		fmt.Println(ui.SectionHeading(fmt.Sprintf("%s · %s", label, formatNumber(len(report.Artists)))))
		tbl := ui.NewTable(
			ui.Column{Header: "#", Align: ui.AlignRight},
			ui.Column{Header: "Artist", Align: ui.AlignLeft},
		)
		for i, a := range report.Artists {
			tbl.AddRow(strconv.Itoa(i+1), a.Name)
		}
		fmt.Println(tbl.String())
	}
}

func confirmPrune(trackCount, artistCount int) (bool, error) {
	fmt.Printf("\nDelete %s track(s) and %s artist(s) from local SQLite? (y/N): ",
		formatNumber(trackCount),
		formatNumber(artistCount),
	)
	reader := bufio.NewReader(os.Stdin)
	line, err := reader.ReadString('\n')
	if err != nil && len(line) == 0 {
		return false, nil
	}
	ans := strings.ToLower(strings.TrimSpace(line))
	return ans == "y" || ans == "yes", nil
}
