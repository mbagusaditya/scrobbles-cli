package cmd

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/output"
	"github.com/mbagusaditya/scrobbles-cli/internal/ui"
)

var latestLimit int

type latestJSONItem struct {
	Rank     int    `json:"rank"`
	PlayedAt string `json:"played_at"`
	Name     string `json:"name"`
	Artist   string `json:"artist,omitempty"`
}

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
	format := getOutputFormat()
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

	switch format {
	case output.FormatJSON:
		data := make([]latestJSONItem, 0, len(items))
		for i, item := range items {
			data = append(data, latestJSONItem{
				Rank:     i + 1,
				PlayedAt: item.PlayedAt.Format(time.RFC3339),
				Name:     item.Name,
				Artist:   item.Detail,
			})
		}
		return output.WriteEnvelope(os.Stdout, fmt.Sprintf("latest %s", strings.ToLower(targetType)), nil, data)

	case output.FormatCSV:
		headers := []string{"rank", "played_at", "name", "artist"}
		rows := make([][]string, 0, len(items))
		for i, item := range items {
			rows = append(rows, []string{
				strconv.Itoa(i + 1),
				item.PlayedAt.Format(time.RFC3339),
				item.Name,
				item.Detail,
			})
		}
		return output.WriteCSV(os.Stdout, headers, rows)
	}

	if len(items) == 0 {
		fmt.Println(ui.Empty("No scrobble history found in the database."))
		return nil
	}

	fmt.Println(ui.Header(fmt.Sprintf("Latest %d %ss", len(items), targetType)))

	hasDetail := false
	for _, item := range items {
		if item.Detail != "" {
			hasDetail = true
			break
		}
	}

	var tbl *ui.Table
	if hasDetail {
		tbl = ui.NewTable(
			ui.Column{Header: "#", Align: ui.AlignRight},
			ui.Column{Header: "Played At", Align: ui.AlignLeft},
			ui.Column{Header: targetType, Align: ui.AlignLeft, MaxW: 45},
			ui.Column{Header: "Artist", Align: ui.AlignLeft, MaxW: 25},
		)
		for i, item := range items {
			tbl.AddRow(strconv.Itoa(i+1), item.PlayedAt.Format("2006-01-02 15:04"), item.Name, item.Detail)
		}
	} else {
		tbl = ui.NewTable(
			ui.Column{Header: "#", Align: ui.AlignRight},
			ui.Column{Header: "Played At", Align: ui.AlignLeft},
			ui.Column{Header: targetType, Align: ui.AlignLeft, MaxW: 45},
		)
		for i, item := range items {
			tbl.AddRow(strconv.Itoa(i+1), item.PlayedAt.Format("2006-01-02 15:04"), item.Name)
		}
	}

	fmt.Println(tbl.String())
	return nil
}
