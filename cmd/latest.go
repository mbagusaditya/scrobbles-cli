package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
)

var latestLimit int

var latestCmd = &cobra.Command{
	Use:   "latest [track|artist|album]",
	Short: "Display most recently played entities",
	Long: `Display distinct recently played artists, albums, or tracks.
Choose one of the subcommands: artist, album, or track.
Defaults to displaying the latest tracks when invoked without a subcommand.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runLatest(cmd, "Track")
	},
}

var latestTrackCmd = &cobra.Command{
	Use:   "track",
	Short: "Display most recently played tracks",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runLatest(cmd, "Track")
	},
}

var latestArtistCmd = &cobra.Command{
	Use:   "artist",
	Short: "Display most recently played artists",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runLatest(cmd, "Artist")
	},
}

var latestAlbumCmd = &cobra.Command{
	Use:   "album",
	Short: "Display most recently played albums",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runLatest(cmd, "Album")
	},
}

func init() {
	rootCmd.AddCommand(latestCmd)
	latestCmd.AddCommand(latestTrackCmd)
	latestCmd.AddCommand(latestArtistCmd)
	latestCmd.AddCommand(latestAlbumCmd)

	latestCmd.PersistentFlags().IntVarP(&latestLimit, "limit", "n", 10, "Number of entries to display (default 10, max 100)")
}

func runLatest(cmd *cobra.Command, targetType string) error {
	ctx := cmd.Context()
	limit := normalizeLimit(latestLimit, 10, 100)

	latestSvc, err := app.LatestService()
	if err != nil {
		return humanizeError(err)
	}

	var items []model.LatestItem
	switch targetType {
	case "Artist":
		items, err = latestSvc.GetLatestArtists(ctx, limit)
	case "Album":
		items, err = latestSvc.GetLatestAlbums(ctx, limit)
	case "Track":
		items, err = latestSvc.GetLatestTracks(ctx, limit)
	}

	if err != nil {
		return humanizeError(err)
	}

	if len(items) == 0 {
		fmt.Println("No scrobble history found in the database.")
		return nil
	}

	fmt.Printf("=== Latest %d %ss ===\n\n", len(items), targetType)

	names := make([]string, len(items))
	for i, item := range items {
		names[i] = item.Name
	}
	maxColWidth := calcColumnWidth(names, 25, 45)

	for i, item := range items {
		timeStr := item.PlayedAt.Format("2006-01-02 15:04")
		if item.Detail != "" {
			fmt.Printf(" %2d.  %s  %s  by %s\n", i+1, timeStr, padRight(item.Name, maxColWidth), item.Detail)
		} else {
			fmt.Printf(" %2d.  %s  %s\n", i+1, timeStr, item.Name)
		}
	}

	return nil
}
