package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/mbagusaditya/scrobbles-cli/internal/output"
)

var (
	app          = NewApp()
	globalFormat string
	globalJSON   bool
	activeFormat = output.FormatTable
)

var rootCmd = &cobra.Command{
	Use:   "scrobbles",
	Short: "Local-first CLI for syncing and analyzing music scrobble history",
	Long: `scrobbles is a local-first CLI for syncing, analyzing, and managing
your music scrobble history (ListenBrainz, teal.fm, Rocksky, and Last.fm) in a
local SQLite database with explicit Turso Cloud backup via 'scrobbles db'.`,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		f, err := output.ParseFormat(globalFormat, globalJSON)
		if err != nil {
			return err
		}
		activeFormat = f
		return nil
	},
	PersistentPostRunE: func(cmd *cobra.Command, args []string) error {
		return app.Close()
	},
	SilenceErrors: true,
	SilenceUsage:  true,
}

func init() {
	rootCmd.PersistentFlags().StringVar(&globalFormat, "format", "table", "Output format: table, json, or csv")
	rootCmd.PersistentFlags().BoolVar(&globalJSON, "json", false, "Shorthand for --format json")
}

func getOutputFormat() output.Format {
	return activeFormat
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
