package cmd

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"
)

var (
	aliasArtist string
	aliasFrom   string
	aliasTo     string
)

var aliasCmd = &cobra.Command{
	Use:   "alias",
	Short: "Manage local track title alias mappings (aliases.json)",
	Long: `Manage track title normalization rules in your local JSON file (~/.config/scrobbles/aliases.json)
to merge duplicate track statistics (e.g., Kanji vs. Romaji variants) without mutating the database.`,
}

var aliasListCmd = &cobra.Command{
	Use:   "list",
	Short: "Display active track alias rules",
	RunE: func(cmd *cobra.Command, args []string) error {
		aliasSvc, err := app.AliasService()
		if err != nil {
			return humanizeError(err)
		}

		aliases := aliasSvc.ListTrackAliases()
		fmt.Printf("Config file: %s\n\n", aliasSvc.ConfigPath())

		if len(aliases) == 0 {
			fmt.Println("No alias rules registered yet.")
			return nil
		}

		fmt.Printf("=== Track Aliases (%d rules) ===\n\n", len(aliases))
		for i, a := range aliases {
			fmt.Printf(" %2d. [%s] %q  ->  %q\n", i+1, a.Artist, a.From, a.To)
		}
		return nil
	},
}

var aliasAddCmd = &cobra.Command{
	Use:     "add",
	Short:   "Add a new track title alias rule",
	Example: `  scrobbles alias add -a "MyGO!!!!!" --from "孤壊牢 - KOKORO" --to "孤壊牢"`,
	RunE: func(cmd *cobra.Command, args []string) error {
		aliasSvc, err := app.AliasService()
		if err != nil {
			return humanizeError(err)
		}

		if err := aliasSvc.AddTrackAlias(aliasArtist, aliasFrom, aliasTo); err != nil {
			return humanizeError(err)
		}

		fmt.Printf("✅ Alias saved: [%s] %q -> %q\n", aliasArtist, aliasFrom, aliasTo)
		return nil
	},
}

var aliasRemoveCmd = &cobra.Command{
	Use:     "remove <index>",
	Aliases: []string{"rm", "delete"},
	Short:   "Remove an alias rule by its index number from 'alias list'",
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

		fmt.Printf("🗑️  Alias removed: [%s] %q -> %q\n", removed.Artist, removed.From, removed.To)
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
}
