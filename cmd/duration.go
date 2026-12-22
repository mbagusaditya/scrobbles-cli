package cmd

import (
	"fmt"
	"os"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/output"
	"github.com/mbagusaditya/scrobbles-cli/internal/service"
	"github.com/mbagusaditya/scrobbles-cli/internal/ui"
)

var (
	durListMissing bool
	durListLimit   int
	durListPage    int
	durArtist      string
	durTrackID     string
)

type durationMissingJSONItem struct {
	Rank   int    `json:"rank"`
	ID     string `json:"id"`
	Artist string `json:"artist"`
	Title  string `json:"title"`
	Album  string `json:"album,omitempty"`
}

var durationCmd = &cobra.Command{
	Use:   "duration [list|set|clear]",
	Short: "Inspect and manually manage track durations (duration_ms)",
	Long: `View active tracks missing duration metadata, manually set track durations
using flexible formats (mm:ss, h:mm:ss, <n>s, <n>ms), or clear duration_ms
back to NULL so resolve --durations can fetch it again.`,
}

var durationListCmd = &cobra.Command{
	Use:   "list",
	Short: "List tracks with missing durations",
	RunE:  runDurationList,
}

var durationSetCmd = &cobra.Command{
	Use:   "set <title> <duration>",
	Short: "Set duration_ms manually for an exact matching track title",
	Args:  cobra.ExactArgs(2),
	RunE:  runDurationSet,
}

var durationClearCmd = &cobra.Command{
	Use:   "clear <title>",
	Short: "Reset duration_ms to NULL for an exact matching track title",
	Args:  cobra.ExactArgs(1),
	RunE:  runDurationClear,
}

func init() {
	rootCmd.AddCommand(durationCmd)
	durationCmd.AddCommand(durationListCmd)
	durationCmd.AddCommand(durationSetCmd)
	durationCmd.AddCommand(durationClearCmd)

	durationListCmd.Flags().BoolVar(&durListMissing, "missing", false, "Show active tracks with NULL or <= 0 duration_ms")
	durationListCmd.Flags().IntVarP(&durListLimit, "limit", "n", 50, "Number of entries per page (default 50, max 200)")
	durationListCmd.Flags().IntVarP(&durListPage, "page", "p", 1, "Page number (default 1)")

	durationSetCmd.Flags().StringVarP(&durArtist, "artist", "a", "", "Disambiguate track by exact artist name")
	durationSetCmd.Flags().StringVar(&durTrackID, "id", "", "Target track by exact UUID")

	durationClearCmd.Flags().StringVarP(&durArtist, "artist", "a", "", "Disambiguate track by exact artist name")
	durationClearCmd.Flags().StringVar(&durTrackID, "id", "", "Target track by exact UUID")
}

func runDurationList(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()
	format := getOutputFormat()
	limit, page := normalizePagination(durListLimit, durListPage, 50, 200)

	svc, err := app.DurationService()
	if err != nil {
		return humanizeError(err)
	}

	tracks, err := svc.ListMissing(ctx)
	if err != nil {
		return humanizeError(err)
	}

	totalItems := len(tracks)
	totalPages := 0
	if totalItems > 0 {
		totalPages = (totalItems + limit - 1) / limit
	}
	startIdx := (page - 1) * limit
	var paged []model.DurationTrack
	if startIdx < totalItems {
		endIdx := startIdx + limit
		if endIdx > totalItems {
			endIdx = totalItems
		}
		paged = tracks[startIdx:endIdx]
	}

	switch format {
	case output.FormatJSON:
		items := make([]durationMissingJSONItem, 0, len(paged))
		for i, t := range paged {
			items = append(items, durationMissingJSONItem{
				Rank:   startIdx + i + 1,
				ID:     t.ID,
				Artist: t.ArtistName,
				Title:  t.Title,
				Album:  t.AlbumName,
			})
		}
		return output.WriteEnvelope(os.Stdout, "duration list", nil, items)

	case output.FormatCSV:
		headers := []string{"rank", "id", "artist", "title", "album"}
		rows := make([][]string, 0, len(paged))
		for i, t := range paged {
			rows = append(rows, []string{
				strconv.Itoa(startIdx + i + 1),
				t.ID,
				t.ArtistName,
				t.Title,
				t.AlbumName,
			})
		}
		return output.WriteCSV(os.Stdout, headers, rows)
	}

	fmt.Println(ui.Header("Tracks Missing Duration"))
	if totalItems == 0 {
		fmt.Println(ui.Empty("All active tracks have duration metadata."))
		return nil
	}
	if len(paged) == 0 {
		fmt.Println(ui.Empty(fmt.Sprintf("Page %d is empty. Total pages available: %d.", page, totalPages)))
		return nil
	}

	tbl := ui.NewTable(
		ui.Column{Header: "#", Align: ui.AlignRight},
		ui.Column{Header: "ID", Align: ui.AlignLeft},
		ui.Column{Header: "Artist", Align: ui.AlignLeft},
		ui.Column{Header: "Title", Align: ui.AlignLeft},
		ui.Column{Header: "Album", Align: ui.AlignLeft},
	)
	for i, t := range paged {
		album := t.AlbumName
		if album == "" {
			album = "-"
		}
		tbl.AddRow(strconv.Itoa(startIdx+i+1), t.ID, t.ArtistName, t.Title, album)
	}
	fmt.Println(tbl.String())
	fmt.Println()
	fmt.Println(ui.Muted.Render(fmt.Sprintf("Showing %d-%d of %s tracks (Page %d/%d)",
		startIdx+1, startIdx+len(paged), formatNumber(totalItems), page, totalPages)))
	if page < totalPages {
		fmt.Println(ui.Tip(fmt.Sprintf("Use '-p %d' to view the next page.", page+1)))
	} else {
		fmt.Println(ui.Tip("Use: scrobbles duration set \"<title>\" <mm:ss|h:mm:ss|Ns|Nms>"))
	}
	return nil
}

func runDurationSet(cmd *cobra.Command, args []string) error {
	title, rawDur := args[0], args[1]
	ms, err := service.ParseDuration(rawDur)
	if err != nil {
		return humanizeError(err)
	}

	ctx := cmd.Context()
	svc, err := app.DurationService()
	if err != nil {
		return humanizeError(err)
	}

	res, err := svc.Set(ctx, title, durArtist, durTrackID, ms)
	if err != nil {
		return humanizeError(err)
	}
	return renderDurationOutcome(title, res)
}

func runDurationClear(cmd *cobra.Command, args []string) error {
	title := args[0]
	ctx := cmd.Context()
	svc, err := app.DurationService()
	if err != nil {
		return humanizeError(err)
	}

	res, err := svc.Clear(ctx, title, durArtist, durTrackID)
	if err != nil {
		return humanizeError(err)
	}
	return renderDurationOutcome(title, res)
}

func renderDurationOutcome(queryTitle string, res *model.DurationUpdateResult) error {
	if len(res.Conflicts) > 0 {
		fmt.Println(ui.Warning.Render(fmt.Sprintf("Ambiguous title %q (%s):", queryTitle, res.ConflictBy)))
		fmt.Println()
		tbl := ui.NewTable(
			ui.Column{Header: "ID", Align: ui.AlignLeft},
			ui.Column{Header: "Artist", Align: ui.AlignLeft},
			ui.Column{Header: "Title", Align: ui.AlignLeft},
			ui.Column{Header: "Album", Align: ui.AlignLeft},
		)
		for _, t := range res.Conflicts {
			album := t.AlbumName
			if album == "" {
				album = "-"
			}
			tbl.AddRow(t.ID, t.ArtistName, t.Title, album)
		}
		fmt.Println(tbl.String())
		fmt.Println()
		fmt.Println(ui.Tip("Re-run with --artist \"<name>\" or --id <track_id> to apply."))
		return nil
	}

	if res.Track.ID == "" {
		fmt.Println(ui.Error.Render(fmt.Sprintf("No exact match found for title %q.", queryTitle)))
		if len(res.Suggests) > 0 {
			fmt.Println()
			fmt.Println(ui.SectionHeading("Did you mean"))
			for _, s := range res.Suggests {
				fmt.Printf("  - %s by %s\n", ui.Highlight.Render(s.Title), ui.Value.Render(s.ArtistName))
			}
		}
		return nil
	}

	oldLabel := "NULL"
	if res.HadOldDur {
		oldLabel = fmt.Sprintf("%s (%d ms)", service.FormatDuration(res.OldDurMs), res.OldDurMs)
	}
	newLabel := "NULL"
	if !res.Cleared {
		newLabel = fmt.Sprintf("%s (%d ms)", service.FormatDuration(res.NewDurMs), res.NewDurMs)
	}

	fmt.Println(ui.Success.Render(fmt.Sprintf(
		"Updated duration for %q by %s: %s -> %s",
		res.Track.Title,
		res.Track.ArtistName,
		oldLabel,
		newLabel,
	)))
	return nil
}
