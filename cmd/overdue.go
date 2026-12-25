package cmd

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/output"
	"github.com/mbagusaditya/scrobbles-cli/internal/ui"
)

var (
	overdueDays     int
	overdueMinPlays int
	overdueLimit    int
)

type overdueJSONItem struct {
	Rank            int     `json:"rank"`
	Name            string  `json:"name"`
	Artist          string  `json:"artist,omitempty"`
	TotalPlays      int     `json:"total_plays"`
	LastPlayed      string  `json:"last_played"`
	DaysAgo         int     `json:"days_ago"`
	AvgIntervalDays float64 `json:"avg_interval_days"`
	OverdueRatio    float64 `json:"overdue_ratio"`
	NormalizedScore float64 `json:"normalized_score"`
	Score           int     `json:"score"`
}

var overdueCmd = &cobra.Command{
	Use:   "overdue [track|artist]",
	Short: "Surface forgotten favorites not played recently",
	Long: `Rank high-play tracks or artists not played within a cooldown window
(default: 90 days) using a normalized overdue score (0.00-1.00, 1 - 1/ratio).
Defaults to tracks when invoked without a subcommand.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runOverdue(cmd, model.OverdueTargetTrack)
	},
}

var overdueTrackCmd = &cobra.Command{
	Use:   "track",
	Short: "Surface forgotten favorite tracks",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runOverdue(cmd, model.OverdueTargetTrack)
	},
}

var overdueArtistCmd = &cobra.Command{
	Use:   "artist",
	Short: "Surface forgotten favorite artists",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runOverdue(cmd, model.OverdueTargetArtist)
	},
}

func init() {
	rootCmd.AddCommand(overdueCmd)
	overdueCmd.AddCommand(overdueTrackCmd)
	overdueCmd.AddCommand(overdueArtistCmd)

	overdueCmd.PersistentFlags().IntVar(&overdueDays, "days", 90, "Minimum days since last play")
	overdueCmd.PersistentFlags().IntVar(&overdueMinPlays, "min-plays", 5, "Minimum total plays required")
	overdueCmd.PersistentFlags().IntVarP(&overdueLimit, "limit", "n", 10, "Number of rows to display (default 10, max 100)")
}

func runOverdue(cmd *cobra.Command, target model.OverdueTarget) error {
	ctx := cmd.Context()
	format := getOutputFormat()
	limit := normalizeLimit(overdueLimit, 10, 100)

	svc, err := app.OverdueService()
	if err != nil {
		return humanizeError(err)
	}

	items, err := svc.GetOverdue(ctx, model.OverdueFilter{
		Target:   target,
		MinDays:  overdueDays,
		MinPlays: overdueMinPlays,
		Limit:    limit,
		Now:      time.Now(),
	})
	if err != nil {
		return humanizeError(err)
	}

	switch format {
	case output.FormatJSON:
		data := make([]overdueJSONItem, 0, len(items))
		for i, item := range items {
			data = append(data, overdueJSONItem{
				Rank:            i + 1,
				Name:            item.Name,
				Artist:          item.Detail,
				TotalPlays:      item.TotalPlays,
				LastPlayed:      item.LastPlayed.Format(time.RFC3339),
				DaysAgo:         item.DaysAgo,
				AvgIntervalDays: item.AvgIntervalDays,
				OverdueRatio:    item.OverdueRatio,
				NormalizedScore: item.NormalizedScore,
				Score:           int(item.Score),
			})
		}
		return output.WriteEnvelope(os.Stdout, fmt.Sprintf("overdue %s", string(target)), nil, data)

	case output.FormatCSV:
		includeArtist := target == model.OverdueTargetTrack
		headers := []string{"rank", "name"}
		if includeArtist {
			headers = append(headers, "artist")
		}
		headers = append(headers, "total_plays", "last_played", "days_ago", "overdue_ratio", "normalized_score", "score")

		rows := make([][]string, 0, len(items))
		for i, item := range items {
			row := []string{strconv.Itoa(i + 1), item.Name}
			if includeArtist {
				row = append(row, item.Detail)
			}
			row = append(row,
				strconv.Itoa(item.TotalPlays),
				item.LastPlayed.Format("2006-01-02"),
				strconv.Itoa(item.DaysAgo),
				fmt.Sprintf("%.2f", item.OverdueRatio),
				fmt.Sprintf("%.2f", item.NormalizedScore),
				strconv.Itoa(int(item.Score)),
			)
			rows = append(rows, row)
		}
		return output.WriteCSV(os.Stdout, headers, rows)
	}

	label := "Tracks"
	colName := "Track"
	if target == model.OverdueTargetArtist {
		label = "Artists"
		colName = "Artist"
	}

	fmt.Println(ui.Header(fmt.Sprintf("Overdue %s (≥%d days, ≥%d plays)", label, overdueDays, overdueMinPlays)))
	if len(items) == 0 {
		fmt.Println(ui.Empty("No forgotten favorites match the current cooldown and play thresholds."))
		return nil
	}

	cols := []ui.Column{
		{Header: "#", Align: ui.AlignRight},
		{Header: colName, Align: ui.AlignLeft, MaxW: 40},
	}
	if target == model.OverdueTargetTrack {
		cols = append(cols, ui.Column{Header: "Artist", Align: ui.AlignLeft, MaxW: 25})
	}
	cols = append(cols,
		ui.Column{Header: "Plays", Align: ui.AlignRight},
		ui.Column{Header: "Last Played", Align: ui.AlignLeft},
		ui.Column{Header: "Days Ago", Align: ui.AlignRight},
		ui.Column{Header: "Ratio", Align: ui.AlignRight},
		ui.Column{Header: "Score", Align: ui.AlignRight},
	)

	tbl := ui.NewTable(cols...)
	for i, item := range items {
		row := []string{strconv.Itoa(i + 1), item.Name}
		if target == model.OverdueTargetTrack {
			row = append(row, item.Detail)
		}
		row = append(row,
			formatNumber(item.TotalPlays),
			item.LastPlayed.Format("2006-01-02"),
			formatNumber(item.DaysAgo),
			fmt.Sprintf("%.1fx", item.OverdueRatio),
			fmt.Sprintf("%.2f", item.NormalizedScore),
		)
		tbl.AddRow(row...)
	}

	fmt.Println(tbl.String())
	return nil
}
