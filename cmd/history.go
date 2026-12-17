package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/mbagusaditya/scrobbles-cli/internal/period"
	"github.com/mbagusaditya/scrobbles-cli/internal/service"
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
)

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
}

func runHistory(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()

	limit, page := normalizePagination(historyLimit, historyPage, 50, 200)

	fromTime, toTime, _, err := period.ParseRange(period.Options{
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

	if len(scrobbles) == 0 {
		fmt.Println("No scrobble history found matching these criteria.")
		return nil
	}

	if historyReverse {
		fmt.Println("=== Scrobble History (Oldest First) ===")
	} else {
		fmt.Println("=== Scrobble History ===")
	}

	for _, sc := range scrobbles {
		playedAtStr := sc.PlayedAt.Format("2006-01-02 15:04:05")

		albumInfo := ""
		if sc.RawAlbum.Valid && sc.RawAlbum.String != "" {
			albumInfo = fmt.Sprintf(" (%s)", sc.RawAlbum.String)
		}

		fmt.Printf("[%s] %s - %s%s\n", playedAtStr, sc.RawArtist, sc.RawTitle, albumInfo)
	}

	fmt.Printf("\nShowing %d results (Page %d)\n", len(scrobbles), page)
	return nil
}
