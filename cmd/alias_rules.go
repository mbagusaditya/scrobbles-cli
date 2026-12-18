package cmd

import (
	"fmt"

	"github.com/mbagusaditya/scrobbles-cli/internal/ui"
	"github.com/spf13/cobra"
)

var (
	artistAliasFrom string
	artistAliasTo   string

	trackAliasArtist string
	trackAliasFrom   string
	trackAliasTo     string
)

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
		fmt.Println(ui.StatusLine("Storage", aliasSvc.ConfigPath(), ui.StatusNeutral))
		fmt.Println()
		if len(aliases) == 0 {
			fmt.Println(ui.Empty("No artist alias rules registered yet."))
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
		fmt.Println(ui.StatusLine("Artist alias saved", fmt.Sprintf("%q -> %q", artistAliasFrom, artistAliasTo), ui.StatusSuccess))
		return nil
	},
}

var aliasArtistRemoveCmd = &cobra.Command{
	Use:     "remove <index>",
	Aliases: []string{"rm", "delete"},
	Short:   "Remove an artist alias rule by its index number from 'alias artist list'",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		idx, err := parseAliasIndex(args[0])
		if err != nil {
			return err
		}
		aliasSvc, err := app.AliasService()
		if err != nil {
			return humanizeError(err)
		}
		removed, err := aliasSvc.RemoveArtistAlias(idx)
		if err != nil {
			return humanizeError(err)
		}
		fmt.Println(ui.StatusLine("Artist alias removed", fmt.Sprintf("%q -> %q", removed.From, removed.To), ui.StatusWarning))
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
		fmt.Println(ui.StatusLine("Storage", aliasSvc.ConfigPath(), ui.StatusNeutral))
		fmt.Println()
		if len(aliases) == 0 {
			fmt.Println(ui.Empty("No track alias rules registered yet."))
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
	fmt.Println(ui.StatusLine("Track alias saved", fmt.Sprintf("[%s] %q -> %q", trackAliasArtist, trackAliasFrom, trackAliasTo), ui.StatusSuccess))
	return nil
}

func runTrackAliasRemove(cmd *cobra.Command, args []string) error {
	idx, err := parseAliasIndex(args[0])
	if err != nil {
		return err
	}
	aliasSvc, err := app.AliasService()
	if err != nil {
		return humanizeError(err)
	}
	removed, err := aliasSvc.RemoveTrackAlias(idx)
	if err != nil {
		return humanizeError(err)
	}
	fmt.Println(ui.StatusLine("Track alias removed", fmt.Sprintf("[%s] %q -> %q", removed.Artist, removed.From, removed.To), ui.StatusWarning))
	return nil
}

func bindTrackAddFlags(c *cobra.Command) {
	c.Flags().StringVarP(&trackAliasArtist, "artist", "a", "", "Artist name (required)")
	c.Flags().StringVar(&trackAliasFrom, "from", "", "Variant/legacy track title to merge (required)")
	c.Flags().StringVar(&trackAliasTo, "to", "", "Target canonical track title (required)")
	_ = c.MarkFlagRequired("artist")
	_ = c.MarkFlagRequired("from")
	_ = c.MarkFlagRequired("to")
}
