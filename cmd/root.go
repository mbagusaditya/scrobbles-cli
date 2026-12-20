package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var app = NewApp()

var rootCmd = &cobra.Command{
	Use:   "scrobbles",
	Short: "Local-first CLI for syncing and analyzing music scrobble history",
	Long: `scrobbles is a local-first CLI for syncing, analyzing, and managing
your music scrobble history (ListenBrainz, teal.fm, Rocksky, and Last.fm) in a
local SQLite database with explicit Turso Cloud backup via 'scrobbles db'.`,
	PersistentPostRunE: func(cmd *cobra.Command, args []string) error {
		return app.Close()
	},
	SilenceErrors: true,
	SilenceUsage:  true,
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
