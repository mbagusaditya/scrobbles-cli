package cmd

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/output"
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
	topCompare   bool
	topArtist    string
	topCopy      bool
)

type topJSONItem struct {
	Rank      int      `json:"rank"`
	Name      string   `json:"name"`
	Artist    string   `json:"artist,omitempty"`
	Count     int      `json:"count"`
	PrevRank  *int     `json:"prev_rank,omitempty"`
	PrevCount *int     `json:"prev_count,omitempty"`
	DeltaRank *int     `json:"delta_rank,omitempty"`
	DeltaPct  *float64 `json:"delta_pct,omitempty"`
}

var topCmd = &cobra.Command{
	Use:   "top [track|artist|album]",
	Short: "Display top-played tracks, artists, or albums",
	Long: `Display ranked lists of your most-played tracks, artists, or albums by scrobble count.
Supports --date builder (e.g., --date 2026-05, --date "2026-05-01 +5d", or --date 2026-05-01+5d),
relative presets (--day, --week, --month, --year, --yesterday, --last-week, --last-month, --last-year),
period-over-period comparison (--compare), and custom date ranges (--from and --to).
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
	topCmd.PersistentFlags().BoolVar(&topCompare, "compare", false, "Show rank and play deltas against the immediately preceding equivalent period")
	topCmd.PersistentFlags().BoolVar(&topCopy, "copy", false, "Copy the generated top report to clipboard")
	topTrackCmd.Flags().StringVarP(&topArtist, "artist", "a", "", "Filter top tracks by artist name (alias-aware)")
}

func runTop(cmd *cobra.Command, targetType string) error {
	ctx := cmd.Context()
	format := getOutputFormat()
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

	var prevFrom, prevTo time.Time
	var prevLabel string
	if topCompare {
		prevFrom, prevTo, prevLabel, err = period.PreviousRange(fromTime, toTime)
		if err != nil {
			return err
		}
	}

	topSvc, err := app.TopService()
	if err != nil {
		return humanizeError(err)
	}

	artistFilter := ""
	if targetType == "Track" {
		artistFilter = topArtist
	}

	filter := model.TopFilter{
		From:    fromTime,
		To:      toTime,
		Limit:   limit,
		Reverse: topReverse,
		Artist:  artistFilter,
	}

	var items []model.TopItem
	if topCompare {
		prevFilter := model.TopFilter{
			From:    prevFrom,
			To:      prevTo,
			Limit:   limit,
			Reverse: topReverse,
			Artist:  artistFilter,
		}
		items, err = topSvc.CompareTop(ctx, targetType, filter, prevFilter)
	} else {
		switch targetType {
		case "Artist":
			items, err = topSvc.GetTopArtists(ctx, filter)
		case "Album":
			items, err = topSvc.GetTopAlbums(ctx, filter)
		case "Track":
			items, err = topSvc.GetTopTracks(ctx, filter)
		}
	}

	if err != nil {
		return humanizeError(err)
	}

	var outBuf bytes.Buffer
	outWriter := io.Writer(os.Stdout)
	if topCopy {
		outWriter = io.MultiWriter(os.Stdout, &outBuf)
	}

	switch format {
	case output.FormatJSON:
		data := make([]topJSONItem, 0, len(items))
		for i, item := range items {
			rank := i + 1
			entry := topJSONItem{
				Rank:   rank,
				Name:   item.Name,
				Artist: item.Detail,
				Count:  item.Count,
			}
			if topCompare {
				pr := item.PrevRank
				pc := item.PrevCount
				entry.PrevRank = &pr
				entry.PrevCount = &pc
				if item.PrevRank > 0 {
					dr := item.PrevRank - rank
					entry.DeltaRank = &dr
				}
				if item.PrevCount > 0 {
					dp := (float64(item.Count-item.PrevCount) / float64(item.PrevCount)) * 100.0
					entry.DeltaPct = &dp
				}
			}
			data = append(data, entry)
		}
		p := &output.Period{
			Label: periodLabel,
		}
		if !fromTime.IsZero() {
			p.From = fromTime.Format(time.RFC3339)
		}
		if !toTime.IsZero() {
			p.To = toTime.Format(time.RFC3339)
		}
		if err := output.WriteEnvelope(outWriter, fmt.Sprintf("top %s", strings.ToLower(targetType)), p, data); err != nil {
			return err
		}
		if topCopy {
			return copyOutput(outBuf.String(), fmt.Sprintf("top %ss", strings.ToLower(targetType)), false)
		}
		return nil

	case output.FormatCSV:
		includeArtist := targetType != "Artist"
		headers := []string{"rank", "name"}
		if includeArtist {
			headers = append(headers, "artist")
		}
		headers = append(headers, "count")
		if topCompare {
			headers = append(headers, "prev_rank", "prev_count")
		}
		rows := make([][]string, 0, len(items))
		for i, item := range items {
			row := []string{strconv.Itoa(i + 1), item.Name}
			if includeArtist {
				row = append(row, item.Detail)
			}
			row = append(row, strconv.Itoa(item.Count))
			if topCompare {
				row = append(row, strconv.Itoa(item.PrevRank), strconv.Itoa(item.PrevCount))
			}
			rows = append(rows, row)
		}
		if err := output.WriteCSV(outWriter, headers, rows); err != nil {
			return err
		}
		if topCopy {
			return copyOutput(outBuf.String(), fmt.Sprintf("top %ss", strings.ToLower(targetType)), false)
		}
		return nil
	}

	heading := fmt.Sprintf("Top %d %ss", limit, targetType)
	if topReverse {
		heading = fmt.Sprintf("Bottom %d %ss", limit, targetType)
	}
	if artistFilter != "" {
		heading = fmt.Sprintf("%s — %s", heading, artistFilter)
	}
	fmt.Fprintln(outWriter, ui.Header(fmt.Sprintf("%s (%s)", heading, periodLabel)))
	if topCompare {
		fmt.Fprintln(outWriter, ui.StatusLine("Compared To", prevLabel, ui.StatusNeutral))
		fmt.Fprintln(outWriter)
	}

	if len(items) == 0 {
		fmt.Fprintln(outWriter, ui.Empty("No scrobble records found for this period."))
		if topCopy {
			return copyOutput(outBuf.String(), fmt.Sprintf("top %ss", strings.ToLower(targetType)), true)
		}
		return nil
	}

	hasDetail := false
	for _, item := range items {
		if item.Detail != "" {
			hasDetail = true
			break
		}
	}

	cols := []ui.Column{
		{Header: "#", Align: ui.AlignRight},
	}
	if topCompare {
		cols = append(cols, ui.Column{Header: "Δ Rank", Align: ui.AlignRight})
	}
	cols = append(cols, ui.Column{Header: targetType, Align: ui.AlignLeft, MaxW: 45})
	if hasDetail {
		cols = append(cols, ui.Column{Header: "Artist", Align: ui.AlignLeft, MaxW: 25})
	}
	cols = append(cols, ui.Column{Header: "Scrobbles", Align: ui.AlignRight})
	if topCompare {
		cols = append(cols, ui.Column{Header: "Δ Plays", Align: ui.AlignRight})
	}

	tbl := ui.NewTable(cols...)
	for i, item := range items {
		row := []string{strconv.Itoa(i + 1)}
		if topCompare {
			row = append(row, formatRankDelta(i+1, item.PrevRank))
		}
		row = append(row, item.Name)
		if hasDetail {
			row = append(row, item.Detail)
		}
		row = append(row, formatNumber(item.Count))
		if topCompare {
			row = append(row, formatPlayDelta(item.Count, item.PrevCount, item.PrevRank == 0))
		}
		tbl.AddRow(row...)
	}

	fmt.Fprintln(outWriter, tbl.String())
	if topCopy {
		return copyOutput(outBuf.String(), fmt.Sprintf("top %ss", strings.ToLower(targetType)), true)
	}
	return nil
}

func formatRankDelta(curRank, prevRank int) string {
	if prevRank == 0 {
		return ui.Success.Render("NEW")
	}
	diff := prevRank - curRank
	if diff > 0 {
		return ui.Success.Render(fmt.Sprintf("▲ +%d", diff))
	}
	if diff < 0 {
		return ui.Error.Render(fmt.Sprintf("▼ %d", diff))
	}
	return ui.Muted.Render("=")
}

func formatPlayDelta(cur, prev int, isNew bool) string {
	if isNew || prev == 0 {
		return ui.Success.Render("NEW")
	}
	diff := cur - prev
	pct := (float64(diff) / float64(prev)) * 100.0
	if diff > 0 {
		return ui.Success.Render(fmt.Sprintf("+%s (+%.1f%%)", formatNumber(diff), pct))
	}
	if diff < 0 {
		return ui.Error.Render(fmt.Sprintf("%s (%.1f%%)", formatNumber(diff), pct))
	}
	return ui.Muted.Render("0 (0.0%)")
}
