package cmd

import (
	"fmt"
	"strconv"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/ui"
	"github.com/spf13/cobra"
)

var (
	aliasListLimit   int
	aliasListReverse bool
)

var aliasCmd = &cobra.Command{
	Use:   "alias",
	Short: "Manage canonical artist and track title alias mappings (SQLite)",
	Long: `Manage artist and track title normalization rules stored in SQLite (artist_aliases & track_aliases)
to merge duplicate statistics (e.g., Kanji vs. Romaji variants) and replicate cleanly via Turso.

Use 'alias import' to migrate rules from ~/.config/scrobbles/aliases.json, 'alias export' to back them up,
and 'alias suggest' to detect candidate duplicate names from local listening history.`,
}

var aliasListCmd = &cobra.Command{
	Use:   "list",
	Short: "Display all active artist and track alias rules",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		aliasSvc, err := app.AliasService()
		if err != nil {
			return humanizeError(err)
		}

		artistAliases := aliasSvc.ListArtistAliases()
		trackAliases := aliasSvc.ListTrackAliases()
		fmt.Println(ui.StatusLine("Storage", aliasSvc.ConfigPath(), ui.StatusNeutral))
		fmt.Println()

		if len(artistAliases) == 0 && len(trackAliases) == 0 {
			fmt.Println(ui.Empty("No alias rules registered yet."))
			return nil
		}

		if len(artistAliases) > 0 {
			printArtistAliasSection(artistAliases, aliasListLimit, aliasListReverse)
			if len(trackAliases) > 0 {
				fmt.Println()
			}
		}
		if len(trackAliases) > 0 {
			printTrackAliasSection(trackAliases, aliasListLimit, aliasListReverse)
		}
		return nil
	},
}

func parseAliasIndex(raw string) (int, error) {
	idx, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("index must be a valid integer: %w", err)
	}
	return idx, nil
}

func aliasSectionHeader(title string, shown, total int) string {
	if shown < total {
		return fmt.Sprintf("%s (showing %d of %d rules)", title, shown, total)
	}
	unit := "rules"
	if total == 1 {
		unit = "rule"
	}
	return fmt.Sprintf("%s (%d %s)", title, total, unit)
}

func selectSliceIndices(total, limit int, reverse bool) []int {
	indices := make([]int, total)
	for i := range total {
		if reverse {
			indices[i] = total - 1 - i
		} else {
			indices[i] = i
		}
	}
	if limit > 0 && limit < len(indices) {
		return indices[:limit]
	}
	return indices
}

func printArtistAliasSection(aliases []model.ArtistAlias, limit int, reverse bool) {
	indices := selectSliceIndices(len(aliases), limit, reverse)
	fmt.Println(ui.SectionHeading(aliasSectionHeader("Artist Aliases", len(indices), len(aliases))))

	numWidth := len(strconv.Itoa(len(aliases)))
	fromWidth := ui.MaxVisualWidth(len(indices), func(i int) string {
		return fmt.Sprintf("%q", aliases[indices[i]].From)
	})

	for _, idx := range indices {
		a := aliases[idx]
		quotedFrom := ui.PadRight(fmt.Sprintf("%q", a.From), fromWidth)
		fmt.Printf("  %s %s  %s  %s\n",
			ui.Muted.Render(fmt.Sprintf("%*d.", numWidth, idx+1)),
			ui.Value.Render(quotedFrom),
			ui.Muted.Render("->"),
			ui.Highlight.Render(fmt.Sprintf("%q", a.To)),
		)
	}
}

func printTrackAliasSection(aliases []model.TrackAlias, limit int, reverse bool) {
	indices := selectSliceIndices(len(aliases), limit, reverse)
	fmt.Println(ui.SectionHeading(aliasSectionHeader("Track Aliases", len(indices), len(aliases))))

	numWidth := len(strconv.Itoa(len(aliases)))
	artistWidth := ui.MaxVisualWidth(len(indices), func(i int) string {
		return fmt.Sprintf("[%s]", aliases[indices[i]].Artist)
	})
	fromWidth := ui.MaxVisualWidth(len(indices), func(i int) string {
		return fmt.Sprintf("%q", aliases[indices[i]].From)
	})

	for _, idx := range indices {
		a := aliases[idx]
		artistTag := ui.PadRight(fmt.Sprintf("[%s]", a.Artist), artistWidth)
		quotedFrom := ui.PadRight(fmt.Sprintf("%q", a.From), fromWidth)
		fmt.Printf("  %s %s %s  %s  %s\n",
			ui.Muted.Render(fmt.Sprintf("%*d.", numWidth, idx+1)),
			ui.Label.Render(artistTag),
			ui.Value.Render(quotedFrom),
			ui.Muted.Render("->"),
			ui.Highlight.Render(fmt.Sprintf("%q", a.To)),
		)
	}
}

func init() {
	rootCmd.AddCommand(aliasCmd)

	aliasCmd.PersistentFlags().IntVarP(&aliasListLimit, "limit", "n", 0, "Maximum number of rules to display (0 = all)")
	aliasCmd.PersistentFlags().BoolVarP(&aliasListReverse, "reverse", "r", false, "Display rules in reverse order (newest first)")

	aliasCmd.AddCommand(aliasListCmd, aliasSuggestCmd, aliasImportCmd, aliasExportCmd)
	aliasImportCmd.Flags().StringVarP(&aliasImportFile, "file", "f", "", "Source JSON file path (default: ~/.config/scrobbles/aliases.json)")
	aliasExportCmd.Flags().StringVarP(&aliasExportFile, "file", "f", "", "Destination JSON file path (default: ~/.config/scrobbles/aliases.json)")

	aliasSuggestCmd.Flags().StringVar(&aliasSuggestType, "type", "all", "Entity type to scan: all, artist, or track")
	aliasSuggestCmd.Flags().StringVarP(&aliasSuggestArtist, "artist", "a", "", "Filter track suggestions to a specific artist")
	aliasSuggestCmd.Flags().IntVar(&aliasSuggestMinPlays, "min-plays", 1, "Ignore variants with fewer plays than this threshold")
	aliasSuggestCmd.Flags().Float64Var(&aliasSuggestMinConfidence, "min-confidence", 0.75, "Minimum confidence threshold (0.0 - 1.0)")
	aliasSuggestCmd.Flags().BoolVar(&aliasSuggestApply, "apply", false, "Interactively confirm and save suggested alias rules")

	aliasCmd.AddCommand(aliasArtistCmd)
	aliasArtistCmd.AddCommand(aliasArtistListCmd, aliasArtistAddCmd, aliasArtistRemoveCmd)
	aliasArtistAddCmd.Flags().StringVar(&artistAliasFrom, "from", "", "Variant/legacy artist name to merge (required)")
	aliasArtistAddCmd.Flags().StringVar(&artistAliasTo, "to", "", "Target canonical artist name (required)")
	_ = aliasArtistAddCmd.MarkFlagRequired("from")
	_ = aliasArtistAddCmd.MarkFlagRequired("to")

	aliasCmd.AddCommand(aliasTrackCmd)
	aliasTrackCmd.AddCommand(aliasTrackListCmd, aliasTrackAddCmd, aliasTrackRemoveCmd)
	bindTrackAddFlags(aliasTrackAddCmd)

	aliasCmd.AddCommand(legacyAliasAddCmd, legacyAliasRemoveCmd)
	bindTrackAddFlags(legacyAliasAddCmd)
}
