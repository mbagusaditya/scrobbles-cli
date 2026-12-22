package cmd

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/output"
	"github.com/mbagusaditya/scrobbles-cli/internal/ui"
)

var (
	listLimit int
	listPage  int
	listCopy  bool
)

type libraryJSONItem struct {
	Rank       int    `json:"rank"`
	Name       string `json:"name"`
	Artist     string `json:"artist,omitempty"`
	TotalPlays int    `json:"total_plays"`
}

type libraryJSONResponse struct {
	Page       int               `json:"page"`
	Limit      int               `json:"limit"`
	TotalItems int               `json:"total_items"`
	TotalPages int               `json:"total_pages"`
	Items      []libraryJSONItem `json:"items"`
}

var listCmd = &cobra.Command{
	Use:     "library [track|artist|album]",
	Aliases: []string{"list"},
	Short:   "Display music library catalog (sorted A-Z)",
	Long: `Display distinct tracks, artists, or albums stored in your local library.
Sorted alphabetically (A-Z) by default with pagination support.
Defaults to displaying the track catalog when invoked without a subcommand.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runLibraryList(cmd, "Track")
	},
}

var listTrackCmd = &cobra.Command{
	Use:   "track",
	Short: "Display catalog of listened tracks",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runLibraryList(cmd, "Track")
	},
}

var listArtistCmd = &cobra.Command{
	Use:   "artist",
	Short: "Display catalog of listened artists",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runLibraryList(cmd, "Artist")
	},
}

var listAlbumCmd = &cobra.Command{
	Use:   "album",
	Short: "Display catalog of listened albums",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runLibraryList(cmd, "Album")
	},
}

func init() {
	rootCmd.AddCommand(listCmd)
	listCmd.AddCommand(listTrackCmd)
	listCmd.AddCommand(listArtistCmd)
	listCmd.AddCommand(listAlbumCmd)

	listCmd.PersistentFlags().IntVarP(&listLimit, "limit", "n", 50, "Number of entries per page (default 50, max 200)")
	listCmd.PersistentFlags().IntVarP(&listPage, "page", "p", 1, "Page number (default 1)")
	listCmd.PersistentFlags().BoolVar(&listCopy, "copy", false, "Copy the generated library listing to clipboard")
}

func runLibraryList(cmd *cobra.Command, targetType string) error {
	ctx := cmd.Context()
	format := getOutputFormat()
	limit, page := normalizePagination(listLimit, listPage, 50, 200)

	librarySvc, err := app.LibraryService()
	if err != nil {
		return humanizeError(err)
	}

	filter := model.LibraryFilter{
		Page:  page,
		Limit: limit,
	}

	var result *model.LibraryResult
	switch targetType {
	case "Artist":
		result, err = librarySvc.ListLibraryArtists(ctx, filter)
	case "Album":
		result, err = librarySvc.ListLibraryAlbums(ctx, filter)
	case "Track":
		result, err = librarySvc.ListLibraryTracks(ctx, filter)
	}

	if err != nil {
		return humanizeError(err)
	}

	startIndex := (page-1)*limit + 1

	var outBuf bytes.Buffer
	outWriter := io.Writer(os.Stdout)
	if listCopy {
		outWriter = io.MultiWriter(os.Stdout, &outBuf)
	}

	switch format {
	case output.FormatJSON:
		items := make([]libraryJSONItem, 0, len(result.Items))
		for i, item := range result.Items {
			items = append(items, libraryJSONItem{
				Rank:       startIndex + i,
				Name:       item.Name,
				Artist:     item.Detail,
				TotalPlays: item.TotalPlays,
			})
		}
		resp := libraryJSONResponse{
			Page:       page,
			Limit:      limit,
			TotalItems: result.TotalItems,
			TotalPages: result.TotalPages,
			Items:      items,
		}
		if err := output.WriteEnvelope(outWriter, fmt.Sprintf("library %s", strings.ToLower(targetType)), nil, resp); err != nil {
			return err
		}
		if listCopy {
			return copyOutput(outBuf.String(), fmt.Sprintf("library %ss", strings.ToLower(targetType)), false)
		}
		return nil

	case output.FormatCSV:
		headers := []string{"rank", "name", "artist", "total_plays"}
		rows := make([][]string, 0, len(result.Items))
		for i, item := range result.Items {
			rows = append(rows, []string{
				strconv.Itoa(startIndex + i),
				item.Name,
				item.Detail,
				strconv.Itoa(item.TotalPlays),
			})
		}
		if err := output.WriteCSV(outWriter, headers, rows); err != nil {
			return err
		}
		if listCopy {
			return copyOutput(outBuf.String(), fmt.Sprintf("library %ss", strings.ToLower(targetType)), false)
		}
		return nil
	}

	if result.TotalItems == 0 {
		fmt.Fprintln(outWriter, ui.Empty(fmt.Sprintf("%s library is empty. No scrobbles have been recorded yet.", targetType)))
		if listCopy {
			return copyOutput(outBuf.String(), fmt.Sprintf("library %ss", strings.ToLower(targetType)), true)
		}
		return nil
	}

	if len(result.Items) == 0 {
		fmt.Fprintln(outWriter, ui.Empty(fmt.Sprintf("Page %d is empty. Total pages available: %d.", page, result.TotalPages)))
		if listCopy {
			return copyOutput(outBuf.String(), fmt.Sprintf("library %ss", strings.ToLower(targetType)), true)
		}
		return nil
	}

	fmt.Fprintln(outWriter, ui.Header(fmt.Sprintf("Library %ss (A-Z)", targetType)))

	hasDetail := false
	for _, item := range result.Items {
		if item.Detail != "" {
			hasDetail = true
			break
		}
	}

	var tbl *ui.Table
	if hasDetail {
		tbl = ui.NewTable(
			ui.Column{Header: "#", Align: ui.AlignRight},
			ui.Column{Header: targetType, Align: ui.AlignLeft, MaxW: 45},
			ui.Column{Header: "Artist", Align: ui.AlignLeft, MaxW: 25},
			ui.Column{Header: "Plays", Align: ui.AlignRight},
		)
		for i, item := range result.Items {
			tbl.AddRow(strconv.Itoa(startIndex+i), item.Name, item.Detail, formatNumber(item.TotalPlays))
		}
	} else {
		tbl = ui.NewTable(
			ui.Column{Header: "#", Align: ui.AlignRight},
			ui.Column{Header: targetType, Align: ui.AlignLeft, MaxW: 45},
			ui.Column{Header: "Plays", Align: ui.AlignRight},
		)
		for i, item := range result.Items {
			tbl.AddRow(strconv.Itoa(startIndex+i), item.Name, formatNumber(item.TotalPlays))
		}
	}

	fmt.Fprintln(outWriter, tbl.String())

	startItem := startIndex
	endItem := startIndex + len(result.Items) - 1

	fmt.Fprintln(outWriter)
	fmt.Fprintln(outWriter, ui.Muted.Render(fmt.Sprintf("Showing %d-%d of %s %ss (Page %d/%d)",
		startItem, endItem, formatNumber(result.TotalItems), targetType, page, result.TotalPages)))

	if page < result.TotalPages {
		fmt.Fprintln(outWriter, ui.Tip(fmt.Sprintf("Use '-p %d' to view the next page.", page+1)))
	}

	if listCopy {
		return copyOutput(outBuf.String(), fmt.Sprintf("library %ss", strings.ToLower(targetType)), true)
	}
	return nil
}
