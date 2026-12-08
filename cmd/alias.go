package cmd

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/mattn/go-runewidth"
	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/spf13/cobra"
)

var (
	artistAliasFrom string
	artistAliasTo   string

	trackAliasArtist string
	trackAliasFrom   string
	trackAliasTo     string

	aliasListLimit   int
	aliasListReverse bool
)

var aliasCmd = &cobra.Command{
	Use:   "alias",
	Short: "Manage local artist and track title alias mappings (aliases.json)",
	Long: `Manage artist and track title normalization rules in your local JSON file (~/.config/scrobbles/aliases.json)
to merge duplicate statistics (e.g., Kanji vs. Romaji variants) without mutating the database.`,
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
		fmt.Printf("Config file: %s\n\n", aliasSvc.ConfigPath())

		if len(artistAliases) == 0 && len(trackAliases) == 0 {
			fmt.Println("No alias rules registered yet.")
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

// --- Artist Alias Subcommands ---

var aliasArtistCmd = &cobra.Command{
	Use:   "artist",
	Short: "Manage artist name alias rules",
}

var aliasArtistListCmd = &cobra.Command{
	Use:   "list",
	Short: "Display active artist alias rules",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		aliasSvc, err := app.AliasService()
		if err != nil {
			return humanizeError(err)
		}

		aliases := aliasSvc.ListArtistAliases()
		fmt.Printf("Config file: %s\n\n", aliasSvc.ConfigPath())

		if len(aliases) == 0 {
			fmt.Println("No artist alias rules registered yet.")
			return nil
		}

		printArtistAliasSection(aliases, aliasListLimit, aliasListReverse)
		return nil
	},
}

var aliasArtistAddCmd = &cobra.Command{
	Use:     "add",
	Short:   "Add a new artist name alias rule",
	Example: `  scrobbles alias artist add --from "トゲナシトゲアリ" --to "TOGENASHI TOGEARI"`,
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		aliasSvc, err := app.AliasService()
		if err != nil {
			return humanizeError(err)
		}

		if err := aliasSvc.AddArtistAlias(artistAliasFrom, artistAliasTo); err != nil {
			return humanizeError(err)
		}

		fmt.Printf("Artist alias saved: %q -> %q\n", artistAliasFrom, artistAliasTo)
		return nil
	},
}

var aliasArtistRemoveCmd = &cobra.Command{
	Use:     "remove <index>",
	Aliases: []string{"rm", "delete"},
	Short:   "Remove an artist alias rule by its index number from 'alias artist list'",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		idx, err := strconv.Atoi(args[0])
		if err != nil {
			return fmt.Errorf("index must be a valid integer: %w", err)
		}

		aliasSvc, err := app.AliasService()
		if err != nil {
			return humanizeError(err)
		}

		removed, err := aliasSvc.RemoveArtistAlias(idx)
		if err != nil {
			return humanizeError(err)
		}

		fmt.Printf("Artist alias removed: %q -> %q\n", removed.From, removed.To)
		return nil
	},
}

// --- Track Alias Subcommands ---

var aliasTrackCmd = &cobra.Command{
	Use:   "track",
	Short: "Manage track title alias rules",
}

var aliasTrackListCmd = &cobra.Command{
	Use:   "list",
	Short: "Display active track title alias rules",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		aliasSvc, err := app.AliasService()
		if err != nil {
			return humanizeError(err)
		}

		aliases := aliasSvc.ListTrackAliases()
		fmt.Printf("Config file: %s\n\n", aliasSvc.ConfigPath())

		if len(aliases) == 0 {
			fmt.Println("No track alias rules registered yet.")
			return nil
		}

		printTrackAliasSection(aliases, aliasListLimit, aliasListReverse)
		return nil
	},
}

var aliasTrackAddCmd = &cobra.Command{
	Use:     "add",
	Short:   "Add a new track title alias rule",
	Example: `  scrobbles alias track add -a "MyGO!!!!!" --from "孤壊牢 - KOKORO" --to "孤壊牢"`,
	Args:    cobra.NoArgs,
	RunE:    runTrackAliasAdd,
}

var aliasTrackRemoveCmd = &cobra.Command{
	Use:     "remove <index>",
	Aliases: []string{"rm", "delete"},
	Short:   "Remove a track alias rule by its index number from 'alias track list'",
	Args:    cobra.ExactArgs(1),
	RunE:    runTrackAliasRemove,
}

// --- Hidden Legacy Track Alias Commands (Backward Compatibility) ---

var legacyAliasAddCmd = &cobra.Command{
	Use:    "add",
	Short:  "Add a new track title alias rule (deprecated: use 'alias track add')",
	Hidden: true,
	Args:   cobra.NoArgs,
	RunE:   runTrackAliasAdd,
}

var legacyAliasRemoveCmd = &cobra.Command{
	Use:     "remove <index>",
	Aliases: []string{"rm", "delete"},
	Short:   "Remove a track alias rule (deprecated: use 'alias track remove')",
	Hidden:  true,
	Args:    cobra.ExactArgs(1),
	RunE:    runTrackAliasRemove,
}

func runTrackAliasAdd(cmd *cobra.Command, args []string) error {
	aliasSvc, err := app.AliasService()
	if err != nil {
		return humanizeError(err)
	}

	if err := aliasSvc.AddTrackAlias(trackAliasArtist, trackAliasFrom, trackAliasTo); err != nil {
		return humanizeError(err)
	}

	fmt.Printf("Track alias saved: [%s] %q -> %q\n", trackAliasArtist, trackAliasFrom, trackAliasTo)
	return nil
}

func runTrackAliasRemove(cmd *cobra.Command, args []string) error {
	idx, err := strconv.Atoi(args[0])
	if err != nil {
		return fmt.Errorf("index must be a valid integer: %w", err)
	}

	aliasSvc, err := app.AliasService()
	if err != nil {
		return humanizeError(err)
	}

	removed, err := aliasSvc.RemoveTrackAlias(idx)
	if err != nil {
		return humanizeError(err)
	}

	fmt.Printf("Track alias removed: [%s] %q -> %q\n", removed.Artist, removed.From, removed.To)
	return nil
}

func aliasSectionHeader(title string, shown, total int) string {
	if shown < total {
		return fmt.Sprintf("=== %s (showing %d of %d rules) ===", title, shown, total)
	}
	unit := "rules"
	if total == 1 {
		unit = "rule"
	}
	return fmt.Sprintf("=== %s (%d %s) ===", title, total, unit)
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
		indices = indices[:limit]
	}
	return indices
}

func padVisualRight(s string, targetWidth int) string {
	w := runewidth.StringWidth(s)
	if w >= targetWidth {
		return s
	}
	return s + strings.Repeat(" ", targetWidth-w)
}

func printArtistAliasSection(aliases []model.ArtistAlias, limit int, reverse bool) {
	indices := selectSliceIndices(len(aliases), limit, reverse)
	fmt.Printf("%s\n\n", aliasSectionHeader("Artist Aliases", len(indices), len(aliases)))

	numWidth := len(strconv.Itoa(len(aliases)))
	maxFromWidth := 0
	for _, idx := range indices {
		quotedFrom := fmt.Sprintf("%q", aliases[idx].From)
		if w := runewidth.StringWidth(quotedFrom); w > maxFromWidth {
			maxFromWidth = w
		}
	}

	for _, idx := range indices {
		a := aliases[idx]
		quotedFrom := padVisualRight(fmt.Sprintf("%q", a.From), maxFromWidth)
		fmt.Printf("  %*d. %s  ->  %q\n", numWidth, idx+1, quotedFrom, a.To)
	}
}

func printTrackAliasSection(aliases []model.TrackAlias, limit int, reverse bool) {
	indices := selectSliceIndices(len(aliases), limit, reverse)
	fmt.Printf("%s\n\n", aliasSectionHeader("Track Aliases", len(indices), len(aliases)))

	numWidth := len(strconv.Itoa(len(aliases)))
	maxArtistWidth := 0
	maxFromWidth := 0
	for _, idx := range indices {
		artistTag := fmt.Sprintf("[%s]", aliases[idx].Artist)
		if w := runewidth.StringWidth(artistTag); w > maxArtistWidth {
			maxArtistWidth = w
		}
		quotedFrom := fmt.Sprintf("%q", aliases[idx].From)
		if w := runewidth.StringWidth(quotedFrom); w > maxFromWidth {
			maxFromWidth = w
		}
	}

	for _, idx := range indices {
		a := aliases[idx]
		artistTag := padVisualRight(fmt.Sprintf("[%s]", a.Artist), maxArtistWidth)
		quotedFrom := padVisualRight(fmt.Sprintf("%q", a.From), maxFromWidth)
		fmt.Printf("  %*d. %s %s  ->  %q\n", numWidth, idx+1, artistTag, quotedFrom, a.To)
	}
}

func bindTrackAddFlags(c *cobra.Command) {
	c.Flags().StringVarP(&trackAliasArtist, "artist", "a", "", "Artist name (required)")
	c.Flags().StringVar(&trackAliasFrom, "from", "", "Variant/legacy track title to merge (required)")
	c.Flags().StringVar(&trackAliasTo, "to", "", "Target canonical track title (required)")

	_ = c.MarkFlagRequired("artist")
	_ = c.MarkFlagRequired("from")
	_ = c.MarkFlagRequired("to")
}

func init() {
	rootCmd.AddCommand(aliasCmd)

	aliasCmd.PersistentFlags().IntVarP(&aliasListLimit, "limit", "n", 0, "Maximum number of rules to display (0 = all)")
	aliasCmd.PersistentFlags().BoolVarP(&aliasListReverse, "reverse", "r", false, "Display rules in reverse order (newest first)")

	// Top-level combined list
	aliasCmd.AddCommand(aliasListCmd)

	// Artist subcommand group
	aliasCmd.AddCommand(aliasArtistCmd)
	aliasArtistCmd.AddCommand(aliasArtistListCmd)
	aliasArtistCmd.AddCommand(aliasArtistAddCmd)
	aliasArtistCmd.AddCommand(aliasArtistRemoveCmd)

	aliasArtistAddCmd.Flags().StringVar(&artistAliasFrom, "from", "", "Variant/legacy artist name to merge (required)")
	aliasArtistAddCmd.Flags().StringVar(&artistAliasTo, "to", "", "Target canonical artist name (required)")
	_ = aliasArtistAddCmd.MarkFlagRequired("from")
	_ = aliasArtistAddCmd.MarkFlagRequired("to")

	// Track subcommand group
	aliasCmd.AddCommand(aliasTrackCmd)
	aliasTrackCmd.AddCommand(aliasTrackListCmd)
	aliasTrackCmd.AddCommand(aliasTrackAddCmd)
	aliasTrackCmd.AddCommand(aliasTrackRemoveCmd)
	bindTrackAddFlags(aliasTrackAddCmd)

	// Legacy hidden commands
	aliasCmd.AddCommand(legacyAliasAddCmd)
	aliasCmd.AddCommand(legacyAliasRemoveCmd)
	bindTrackAddFlags(legacyAliasAddCmd)
}
