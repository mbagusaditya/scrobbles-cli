package cmd

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/mbagusaditya/scrobbles-cli/internal/output"
	"github.com/mbagusaditya/scrobbles-cli/internal/period"
	"github.com/mbagusaditya/scrobbles-cli/internal/service"
	"github.com/mbagusaditya/scrobbles-cli/internal/ui"
)

var (
	historyArtist    string
	historyAlbum     string
	historyDate      string
	historyFrom      string
	historyTo        string
	historyDay       bool
	historyWeek      bool
	historyMonth     bool
	historyYear      bool
	historyYesterday bool
	historyLastWeek  bool
	historyLastMonth bool
	historyLastYear  bool
	historyLimit     int
	historyPage      int
	historyReverse   bool
	historyCopy      bool
)

type historyJSONItem struct {
	ID       string `json:"id"`
	PlayedAt string `json:"played_at"`
	Artist   string `json:"artist"`
	Track    string `json:"track"`
	Album    string `json:"album,omitempty"`
}

var historyCmd = &cobra.Command{
	Use:     "history",
	Aliases: []string{"log", "logs"},
	Short:   "Display chronological scrobble history from the database",
	Long: `Display chronological scrobble playback logs (newest first by default, or oldest first with --reverse).
Supports filtering by artist name, album name, --date builder (e.g., --date 2026-05 or --date 2026-05-01+5d),
relative presets (--day, --week, --month, --year, --yesterday, --last-week, --last-month, --last-year),
custom date ranges (--from / --to), and pagination (-n / -p).`,
	Args: cobra.NoArgs,
	RunE: runHistory,
}

func init() {
	rootCmd.AddCommand(historyCmd)

	historyCmd.Flags().StringVarP(&historyArtist, "artist", "a", "", "Exact artist name filter")
	historyCmd.Flags().StringVar(&historyAlbum, "album", "", "Exact album name filter")
	historyCmd.Flags().StringVar(&historyDate, "date", "", "Date range builder (e.g., \"2026-05\", \"2026-05-01 +5d\", \"yesterday\")")
	historyCmd.Flags().StringVar(&historyFrom, "from", "", "Start date boundary (format: YYYY-MM-DD)")
	historyCmd.Flags().StringVar(&historyTo, "to", "", "End date boundary (format: YYYY-MM-DD)")
	historyCmd.Flags().BoolVar(&historyDay, "day", false, "Today's playback logs")
	historyCmd.Flags().BoolVar(&historyWeek, "week", false, "Last 7 days playback logs")
	historyCmd.Flags().BoolVar(&historyMonth, "month", false, "Current month playback logs")
	historyCmd.Flags().BoolVar(&historyYear, "year", false, "Current year playback logs")
	historyCmd.Flags().BoolVar(&historyYesterday, "yesterday", false, "Yesterday's playback logs")
	historyCmd.Flags().BoolVar(&historyLastWeek, "last-week", false, "Previous 7-day period playback logs")
	historyCmd.Flags().BoolVar(&historyLastMonth, "last-month", false, "Previous calendar month playback logs")
	historyCmd.Flags().BoolVar(&historyLastYear, "last-year", false, "Previous calendar year playback logs")
	historyCmd.Flags().IntVarP(&historyLimit, "limit", "n", 50, "Number of entries per page (default 50, max 200)")
	historyCmd.Flags().IntVarP(&historyPage, "page", "p", 1, "Pagination page number (default 1)")
	historyCmd.Flags().BoolVarP(&historyReverse, "reverse", "r", false, "Display oldest playback logs first (ascending order)")
	historyCmd.Flags().BoolVar(&historyCopy, "copy", false, "Copy the generated history output to clipboard")
}

func runHistory(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()
	format := getOutputFormat()

	limit, page := normalizePagination(historyLimit, historyPage, 50, 200)

	fromTime, toTime, periodLabel, err := period.ParseRange(period.Options{
		Date:      historyDate,
		From:      historyFrom,
		To:        historyTo,
		Day:       historyDay,
		Week:      historyWeek,
		Month:     historyMonth,
		Year:      historyYear,
		Yesterday: historyYesterday,
		LastWeek:  historyLastWeek,
		LastMonth: historyLastMonth,
		LastYear:  historyLastYear,
	})
	if err != nil {
		return err
	}

	scrobbleSvc, err := app.ScrobbleService()
	if err != nil {
		return humanizeError(err)
	}

	scrobbles, err := scrobbleSvc.ListScrobbles(ctx, service.ListFilter{
		Artist:  historyArtist,
		Album:   historyAlbum,
		From:    fromTime,
		To:      toTime,
		Limit:   limit,
		Page:    page,
		Reverse: historyReverse,
	})
	if err != nil {
		return humanizeError(err)
	}

	var outBuf bytes.Buffer
	outWriter := io.Writer(os.Stdout)
	if historyCopy {
		outWriter = io.MultiWriter(os.Stdout, &outBuf)
	}

	switch format {
	case output.FormatJSON:
		data := make([]historyJSONItem, 0, len(scrobbles))
		for _, sc := range scrobbles {
			album := ""
			if sc.RawAlbum.Valid {
				album = sc.RawAlbum.String
			}
			data = append(data, historyJSONItem{
				ID:       sc.ID,
				PlayedAt: sc.PlayedAt.Format(time.RFC3339),
				Artist:   sc.RawArtist,
				Track:    sc.RawTitle,
				Album:    album,
			})
		}
		var p *output.Period
		if periodLabel != "" || !fromTime.IsZero() || !toTime.IsZero() {
			p = &output.Period{Label: periodLabel}
			if !fromTime.IsZero() {
				p.From = fromTime.Format(time.RFC3339)
			}
			if !toTime.IsZero() {
				p.To = toTime.Format(time.RFC3339)
			}
		}
		if err := output.WriteEnvelope(outWriter, "history", p, data); err != nil {
			return err
		}
		if historyCopy {
			return copyOutput(outBuf.String(), "scrobble history", false)
		}
		return nil

	case output.FormatCSV:
		headers := []string{"played_at", "artist", "track", "album"}
		rows := make([][]string, 0, len(scrobbles))
		for _, sc := range scrobbles {
			album := ""
			if sc.RawAlbum.Valid {
				album = sc.RawAlbum.String
			}
			rows = append(rows, []string{
				sc.PlayedAt.Format(time.RFC3339),
				sc.RawArtist,
				sc.RawTitle,
				album,
			})
		}
		if err := output.WriteCSV(outWriter, headers, rows); err != nil {
			return err
		}
		if historyCopy {
			return copyOutput(outBuf.String(), "scrobble history", false)
		}
		return nil
	}

	if len(scrobbles) == 0 {
		fmt.Fprintln(outWriter, ui.Empty("No scrobble history found matching these criteria."))
		if historyCopy {
			return copyOutput(outBuf.String(), "scrobble history", true)
		}
		return nil
	}

	if historyReverse {
		fmt.Fprintln(outWriter, ui.Header("Scrobble History (Oldest First)"))
	} else {
		fmt.Fprintln(outWriter, ui.Header("Scrobble History"))
	}

	hasAlbum := false
	for _, sc := range scrobbles {
		if sc.RawAlbum.Valid && sc.RawAlbum.String != "" {
			hasAlbum = true
			break
		}
	}

	var tbl *ui.Table
	if hasAlbum {
		tbl = ui.NewTable(
			ui.Column{Header: "Played At", Align: ui.AlignLeft},
			ui.Column{Header: "Artist", Align: ui.AlignLeft, MaxW: 24},
			ui.Column{Header: "Track", Align: ui.AlignLeft, MaxW: 36},
			ui.Column{Header: "Album", Align: ui.AlignLeft, MaxW: 26},
		)
		for _, sc := range scrobbles {
			album := ""
			if sc.RawAlbum.Valid {
				album = sc.RawAlbum.String
			}
			tbl.AddRow(sc.PlayedAt.Format("2006-01-02 15:04:05"), sc.RawArtist, sc.RawTitle, album)
		}
	} else {
		tbl = ui.NewTable(
			ui.Column{Header: "Played At", Align: ui.AlignLeft},
			ui.Column{Header: "Artist", Align: ui.AlignLeft, MaxW: 26},
			ui.Column{Header: "Track", Align: ui.AlignLeft, MaxW: 44},
		)
		for _, sc := range scrobbles {
			tbl.AddRow(sc.PlayedAt.Format("2006-01-02 15:04:05"), sc.RawArtist, sc.RawTitle)
		}
	}

	fmt.Fprintln(outWriter, tbl.String())
	fmt.Fprintln(outWriter)
	fmt.Fprintln(outWriter, ui.Muted.Render(fmt.Sprintf("Showing %d results (Page %d)", len(scrobbles), page)))
	if historyCopy {
		return copyOutput(outBuf.String(), "scrobble history", true)
	}
	return nil
}
