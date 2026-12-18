package cmd

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/period"
	"github.com/mbagusaditya/scrobbles-cli/internal/ui"
)

var (
	topDate      string
	topFrom      string
	topTo        string
	topDay       bool
	topWeek      bool
	topMonth     bool
	topYear      bool
	topYesterday bool
	topLastWeek  bool
	topLastMonth bool
	topLastYear  bool
	topLimit     int
	topReverse   bool
)

var topCmd = &cobra.Command{
	Use:   "top [track|artist|album]",
	Short: "Display top-played tracks, artists, or albums",
	Long: `Display ranked lists of your most-played tracks, artists, or albums by scrobble count.
Supports --date builder (e.g., --date 2026-05, --date "2026-05-01 +5d", or --date 2026-05-01+5d),
relative presets (--day, --week, --month, --year, --yesterday, --last-week, --last-month, --last-year),
and custom date ranges (--from and --to).
Defaults to displaying top tracks when invoked without a subcommand.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTop(cmd, "Track")
	},
}

var topTrackCmd = &cobra.Command{
	Use:   "track",
	Short: "Display top tracks",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTop(cmd, "Track")
	},
}

var topArtistCmd = &cobra.Command{
	Use:   "artist",
	Short: "Display top artists",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTop(cmd, "Artist")
	},
}

var topAlbumCmd = &cobra.Command{
	Use:   "album",
	Short: "Display top albums",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTop(cmd, "Album")
	},
}

func init() {
	rootCmd.AddCommand(topCmd)
	topCmd.AddCommand(topTrackCmd)
	topCmd.AddCommand(topArtistCmd)
	topCmd.AddCommand(topAlbumCmd)

	topCmd.PersistentFlags().StringVar(&topDate, "date", "", "Date range builder (e.g., \"2026-05\", \"2026-05-01 +5d\", \"yesterday\")")
	topCmd.PersistentFlags().StringVar(&topFrom, "from", "", "Start date boundary (format: YYYY-MM-DD)")
	topCmd.PersistentFlags().StringVar(&topTo, "to", "", "End date boundary (format: YYYY-MM-DD)")
	topCmd.PersistentFlags().BoolVar(&topDay, "day", false, "Today's rankings")
	topCmd.PersistentFlags().BoolVar(&topWeek, "week", false, "Last 7 days rankings")
	topCmd.PersistentFlags().BoolVar(&topMonth, "month", false, "Current month rankings")
	topCmd.PersistentFlags().BoolVar(&topYear, "year", false, "Current year rankings")
	topCmd.PersistentFlags().BoolVar(&topYesterday, "yesterday", false, "Yesterday's rankings")
	topCmd.PersistentFlags().BoolVar(&topLastWeek, "last-week", false, "Previous 7-day period rankings")
	topCmd.PersistentFlags().BoolVar(&topLastMonth, "last-month", false, "Previous calendar month rankings")
	topCmd.PersistentFlags().BoolVar(&topLastYear, "last-year", false, "Previous calendar year rankings")
	topCmd.PersistentFlags().IntVarP(&topLimit, "limit", "n", 10, "Number of rows to display (default 10, max 100)")
	topCmd.PersistentFlags().BoolVarP(&topReverse, "reverse", "r", false, "Sort in ascending order (least-played first)")
}

func runTop(cmd *cobra.Command, targetType string) error {
	ctx := cmd.Context()
	limit := normalizeLimit(topLimit, 10, 100)

	fromTime, toTime, periodLabel, err := period.ParseRange(period.Options{
		Date:      topDate,
		From:      topFrom,
		To:        topTo,
		Day:       topDay,
		Week:      topWeek,
		Month:     topMonth,
		Year:      topYear,
		Yesterday: topYesterday,
		LastWeek:  topLastWeek,
		LastMonth: topLastMonth,
		LastYear:  topLastYear,
	})
	if err != nil {
		return err
	}

	topSvc, err := app.TopService()
	if err != nil {
		return humanizeError(err)
	}

	filter := model.TopFilter{
		From:    fromTime,
		To:      toTime,
		Limit:   limit,
		Reverse: topReverse,
	}

	var items []model.TopItem
	switch targetType {
	case "Artist":
		items, err = topSvc.GetTopArtists(ctx, filter)
	case "Album":
		items, err = topSvc.GetTopAlbums(ctx, filter)
	case "Track":
		items, err = topSvc.GetTopTracks(ctx, filter)
	}

	if err != nil {
		return humanizeError(err)
	}

	heading := fmt.Sprintf("Top %d %ss", limit, targetType)
	if topReverse {
		heading = fmt.Sprintf("Bottom %d %ss", limit, targetType)
	}
	fmt.Println(ui.Header(fmt.Sprintf("%s (%s)", heading, periodLabel)))

	if len(items) == 0 {
		fmt.Println(ui.Empty("No scrobble records found for this period."))
		return nil
	}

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
			ui.Column{Header: targetType, Align: ui.AlignLeft, MaxW: 45},
			ui.Column{Header: "Artist", Align: ui.AlignLeft, MaxW: 25},
			ui.Column{Header: "Scrobbles", Align: ui.AlignRight},
		)
		for i, item := range items {
			tbl.AddRow(strconv.Itoa(i+1), item.Name, item.Detail, formatNumber(item.Count))
		}
	} else {
		tbl = ui.NewTable(
			ui.Column{Header: "#", Align: ui.AlignRight},
			ui.Column{Header: targetType, Align: ui.AlignLeft, MaxW: 45},
			ui.Column{Header: "Scrobbles", Align: ui.AlignRight},
		)
		for i, item := range items {
			tbl.AddRow(strconv.Itoa(i+1), item.Name, formatNumber(item.Count))
		}
	}

	fmt.Println(tbl.String())
	return nil
}
