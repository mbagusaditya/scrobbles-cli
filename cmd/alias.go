package cmd

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/ui"
	"github.com/spf13/cobra"
)

var (
	aliasListLimit   int
	aliasListReverse bool
	aliasAuditArtist string
)

var aliasCmd = &cobra.Command{
	Use:   "alias",
	Short: "Manage canonical artist and track title alias mappings (SQLite)",
	Long: `Manage artist and track title normalization rules stored in SQLite (artist_aliases & track_aliases)
to merge duplicate statistics (e.g., Kanji vs. Romaji variants) and replicate cleanly via Turso.

Use 'alias import' to migrate rules from ~/.config/scrobbles/aliases.json, 'alias export' to back them up,
'alias suggest' to detect candidate duplicate names from local listening history,
and 'alias audit' to inspect wrong-mappings, conflicts, near-duplicates, and orphan alias rules.`,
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

var aliasAuditCmd = &cobra.Command{
	Use:   "audit",
	Short: "Audit alias rules and linked scrobbles for wrong-mappings and drift (read-only)",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		aliasSvc, err := app.AliasService()
		if err != nil {
			return humanizeError(err)
		}

		res, err := aliasSvc.Audit(cmd.Context(), model.AliasAuditOptions{
			Artist: aliasAuditArtist,
		})
		if err != nil {
			return humanizeError(err)
		}

		limit := aliasListLimit
		if limit <= 0 {
			limit = 25
		}

		fmt.Println(ui.Header("Alias & Mapping Audit (read-only)"))
		rows := []ui.KV{
			{Label: "Non-NULL Raw Rows", Value: formatNumber(res.ScannedRows)},
			{Label: "Alias Conflicts", Value: formatNumber(len(res.Conflicts)), Highlight: len(res.Conflicts) > 0},
			{Label: "Linked Mismatches", Value: formatNumber(len(res.Mismatches)), Highlight: len(res.Mismatches) > 0},
			{Label: "Near-Duplicates", Value: formatNumber(len(res.NearDuplicates)), Highlight: len(res.NearDuplicates) > 0},
			{Label: "Orphan Aliases", Value: formatNumber(len(res.Orphans)), Highlight: len(res.Orphans) > 0},
		}
		if strings.TrimSpace(aliasAuditArtist) != "" {
			rows = append(rows, ui.KV{Label: "Artist Filter", Value: aliasAuditArtist})
		}
		fmt.Println(ui.KeyValues(rows))

		if len(res.Conflicts) == 0 && len(res.Mismatches) == 0 && len(res.NearDuplicates) == 0 && len(res.Orphans) == 0 {
			fmt.Println()
			fmt.Println(ui.Empty("No alias conflicts, mismatches, near-duplicates, or orphan rules found."))
			return nil
		}

		if len(res.Conflicts) > 0 {
			show := min(len(res.Conflicts), limit)
			fmt.Println()
			fmt.Println(ui.SectionHeading(fmt.Sprintf("Alias Conflicts (showing %d of %d)", show, len(res.Conflicts))))
			for i := range show {
				c := res.Conflicts[i]
				played := time.Unix(c.PlayedAt, 0).Local().Format("2006-01-02 15:04:05")
				fmt.Printf("  %s %s %s linked=%q — %q %s resolved=%q — %q %s\n",
					ui.Error.Render("CONFLICT:"),
					ui.Value.Render(played),
					ui.Muted.Render("|"),
					c.LinkedArtist, c.LinkedTitle,
					ui.Muted.Render("!="),
					c.ResolvedArtist, c.ResolvedTitle,
					ui.Muted.Render(fmt.Sprintf("(id: %s)", shortID(c.ID))),
				)
			}
		}

		if len(res.Mismatches) > 0 {
			show := min(len(res.Mismatches), limit)
			fmt.Println()
			fmt.Println(ui.SectionHeading(fmt.Sprintf("Linked Mismatches / Redundant Raw (showing %d of %d)", show, len(res.Mismatches))))
			for i := range show {
				m := res.Mismatches[i]
				played := time.Unix(m.PlayedAt, 0).Local().Format("2006-01-02 15:04:05")
				fmt.Printf("  %s %s %s [%s] %q — %q %s\n",
					ui.Warning.Render("MISMATCH:"),
					ui.Value.Render(played),
					ui.Muted.Render("|"),
					m.Field, m.RawArtist, m.RawTitle,
					ui.Muted.Render(fmt.Sprintf("(%s | id: %s)", m.Reason, shortID(m.ID))),
				)
			}
		}

		if len(res.NearDuplicates) > 0 {
			show := min(len(res.NearDuplicates), limit)
			fmt.Println()
			fmt.Println(ui.SectionHeading(fmt.Sprintf("Unicode / Casing Near-Duplicates (showing %d of %d)", show, len(res.NearDuplicates))))
			for i := range show {
				nd := res.NearDuplicates[i]
				label := nd.Kind
				if nd.Artist != "" {
					label = fmt.Sprintf("track [%s]", nd.Artist)
				}
				fmt.Printf("  %s [%s] %s\n",
					ui.Warning.Render("DUP     :"),
					ui.Label.Render(label),
					strings.Join(nd.Variants, "  |  "),
				)
			}
		}

		if len(res.Orphans) > 0 {
			show := min(len(res.Orphans), limit)
			fmt.Println()
			fmt.Println(ui.SectionHeading(fmt.Sprintf("Orphan / Stale Alias Rules (showing %d of %d)", show, len(res.Orphans))))
			for i := range show {
				o := res.Orphans[i]
				if o.Kind == "artist" {
					fmt.Printf("  %s [artist] %q -> %q\n", ui.Muted.Render("ORPHAN  :"), o.From, o.To)
				} else {
					fmt.Printf("  %s [track %s] %q -> %q\n", ui.Muted.Render("ORPHAN  :"), o.Artist, o.From, o.To)
				}
			}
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

	aliasCmd.AddCommand(aliasListCmd, aliasAuditCmd, aliasSuggestCmd, aliasImportCmd, aliasExportCmd)
	aliasAuditCmd.Flags().StringVarP(&aliasAuditArtist, "artist", "a", "", "Filter audit to a specific artist")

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
