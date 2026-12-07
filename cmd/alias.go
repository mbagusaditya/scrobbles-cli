package cmd

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"
)

var (
	aliasArtist     string
	aliasFrom       string
	aliasTo         string
	artistAliasFrom string
	artistAliasTo   string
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
			fmt.Printf("=== Artist Aliases (%d rules) ===\n\n", len(artistAliases))
			for i, a := range artistAliases {
				fmt.Printf(" %2d. %q  ->  %q\n", i+1, a.From, a.To)
			}
			if len(trackAliases) > 0 {
				fmt.Println()
			}
		}

		if len(trackAliases) > 0 {
			fmt.Printf("=== Track Aliases (%d rules) ===\n\n", len(trackAliases))
			for i, a := range trackAliases {
				fmt.Printf(" %2d. [%s] %q  ->  %q\n", i+1, a.Artist, a.From, a.To)
			}
		}
		return nil
	},
}

var aliasAddCmd = &cobra.Command{
	Use:     "add",
	Short:   "Add a new track title alias rule",
	Example: `  scrobbles alias add -a "MyGO!!!!!" --from "孤壊牢 - KOKORO" --to "孤壊牢"`,
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		aliasSvc, err := app.AliasService()
		if err != nil {
			return humanizeError(err)
		}

		if err := aliasSvc.AddTrackAlias(aliasArtist, aliasFrom, aliasTo); err != nil {
			return humanizeError(err)
		}

		fmt.Printf("Track alias saved: [%s] %q -> %q\n", aliasArtist, aliasFrom, aliasTo)
		return nil
	},
}

var aliasRemoveCmd = &cobra.Command{
	Use:     "remove <index>",
	Aliases: []string{"rm", "delete"},
	Short:   "Remove a track alias rule by its index number from 'alias list'",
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

		removed, err := aliasSvc.RemoveTrackAlias(idx)
		if err != nil {
			return humanizeError(err)
		}

		fmt.Printf("Track alias removed: [%s] %q -> %q\n", removed.Artist, removed.From, removed.To)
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

		fmt.Printf("=== Artist Aliases (%d rules) ===\n\n", len(aliases))
		for i, a := range aliases {
			fmt.Printf(" %2d. %q  ->  %q\n", i+1, a.From, a.To)
		}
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

func init() {
	rootCmd.AddCommand(aliasCmd)
	aliasCmd.AddCommand(aliasListCmd)
	aliasCmd.AddCommand(aliasAddCmd)
	aliasCmd.AddCommand(aliasRemoveCmd)

	aliasAddCmd.Flags().StringVarP(&aliasArtist, "artist", "a", "", "Artist name (required)")
	aliasAddCmd.Flags().StringVar(&aliasFrom, "from", "", "Variant/legacy track title to merge (required)")
	aliasAddCmd.Flags().StringVar(&aliasTo, "to", "", "Target canonical track title (required)")

	_ = aliasAddCmd.MarkFlagRequired("artist")
	_ = aliasAddCmd.MarkFlagRequired("from")
	_ = aliasAddCmd.MarkFlagRequired("to")

	aliasCmd.AddCommand(aliasArtistCmd)
	aliasArtistCmd.AddCommand(aliasArtistListCmd)
	aliasArtistCmd.AddCommand(aliasArtistAddCmd)
	aliasArtistCmd.AddCommand(aliasArtistRemoveCmd)

	aliasArtistAddCmd.Flags().StringVar(&artistAliasFrom, "from", "", "Variant/legacy artist name to merge (required)")
	aliasArtistAddCmd.Flags().StringVar(&artistAliasTo, "to", "", "Target canonical artist name (required)")

	_ = aliasArtistAddCmd.MarkFlagRequired("from")
	_ = aliasArtistAddCmd.MarkFlagRequired("to")
}
