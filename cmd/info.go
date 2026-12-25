package cmd

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/output"
	"github.com/mbagusaditya/scrobbles-cli/internal/period"
	"github.com/mbagusaditya/scrobbles-cli/internal/ui"
)

var (
	infoArtist    string
	infoDate      string
	infoFrom      string
	infoTo        string
	infoDay       bool
	infoWeek      bool
	infoMonth     bool
	infoYear      bool
	infoYesterday bool
	infoLastWeek  bool
	infoLastMonth bool
	infoLastYear  bool
)

var infoCmd = &cobra.Command{
	Use:   "info [track|artist|album] <query>",
	Short: "Display local metadata and personal statistics for a music entity",
	Long: `Display local master metadata and personal listening statistics
from your local SQLite database for a specific artist, album, or track.`,
}

var infoArtistCmd = &cobra.Command{
	Use:   "artist <name>",
	Short: "Display local artist information",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runInfo(cmd, "Artist", args[0])
	},
}

var infoAlbumCmd = &cobra.Command{
	Use:   "album <title>",
	Short: "Display local album information",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runInfo(cmd, "Album", args[0])
	},
}

var infoTrackCmd = &cobra.Command{
	Use:   "track <title>",
	Short: "Display local track information",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runInfo(cmd, "Track", args[0])
	},
}

func init() {
	rootCmd.AddCommand(infoCmd)
	infoCmd.AddCommand(infoArtistCmd)
	infoCmd.AddCommand(infoAlbumCmd)
	infoCmd.AddCommand(infoTrackCmd)

	infoCmd.PersistentFlags().StringVarP(&infoArtist, "artist", "a", "", "Artist name (optional for track/album)")
	infoCmd.PersistentFlags().StringVar(&infoDate, "date", "", "Date range builder (e.g., \"2026-05\", \"2026-05-01 +5d\", \"yesterday\")")
	infoCmd.PersistentFlags().StringVar(&infoFrom, "from", "", "Start date boundary for statistics (format: YYYY-MM-DD)")
	infoCmd.PersistentFlags().StringVar(&infoTo, "to", "", "End date boundary for statistics (format: YYYY-MM-DD)")
	infoCmd.PersistentFlags().BoolVar(&infoDay, "day", false, "Today's statistics")
	infoCmd.PersistentFlags().BoolVar(&infoWeek, "week", false, "Last 7 days statistics")
	infoCmd.PersistentFlags().BoolVar(&infoMonth, "month", false, "Current month statistics")
	infoCmd.PersistentFlags().BoolVar(&infoYear, "year", false, "Current year statistics")
	infoCmd.PersistentFlags().BoolVar(&infoYesterday, "yesterday", false, "Yesterday's statistics")
	infoCmd.PersistentFlags().BoolVar(&infoLastWeek, "last-week", false, "Previous 7-day period statistics")
	infoCmd.PersistentFlags().BoolVar(&infoLastMonth, "last-month", false, "Previous calendar month statistics")
	infoCmd.PersistentFlags().BoolVar(&infoLastYear, "last-year", false, "Previous calendar year statistics")
}

func formatTotalPlaytime(totalSec int64) string {
	if totalSec <= 0 {
		return "-"
	}
	days := totalSec / 86400
	rem := totalSec % 86400
	hours := rem / 3600
	mins := (rem % 3600) / 60
	if days > 0 {
		return fmt.Sprintf("%dd %dh %dm", days, hours, mins)
	}
	if hours > 0 {
		return fmt.Sprintf("%dh %dm", hours, mins)
	}
	return fmt.Sprintf("%dm %ds", mins, rem%60)
}

func runInfo(cmd *cobra.Command, targetType, query string) error {
	ctx := cmd.Context()
	format := getOutputFormat()
	if format == output.FormatCSV {
		return output.UnsupportedCSVError("info")
	}

	fromTime, toTime, periodLabel, err := period.ParseRange(period.Options{
		Date:      infoDate,
		From:      infoFrom,
		To:        infoTo,
		Day:       infoDay,
		Week:      infoWeek,
		Month:     infoMonth,
		Year:      infoYear,
		Yesterday: infoYesterday,
		LastWeek:  infoLastWeek,
		LastMonth: infoLastMonth,
		LastYear:  infoLastYear,
	})
	if err != nil {
		return err
	}

	filter := model.InfoFilter{
		Query:  query,
		Artist: infoArtist,
		From:   fromTime,
		To:     toTime,
	}

	infoSvc, err := app.InfoService()
	if err != nil {
		return humanizeError(err)
	}

	var res *model.EntityInfoResult
	switch targetType {
	case "Artist":
		res, err = infoSvc.GetArtistInfo(ctx, filter)
	case "Album":
		res, err = infoSvc.GetAlbumInfo(ctx, filter)
	case "Track":
		res, err = infoSvc.GetTrackInfo(ctx, filter)
	}

	if err != nil {
		return humanizeError(err)
	}

	if format == output.FormatJSON {
		p := &output.Period{Label: periodLabel}
		if !fromTime.IsZero() {
			p.From = fromTime.Format(time.RFC3339)
		}
		if !toTime.IsZero() {
			p.To = toTime.Format(time.RFC3339)
		}
		return output.WriteEnvelope(os.Stdout, fmt.Sprintf("info %s", strings.ToLower(targetType)), p, res)
	}

	fmt.Println(ui.Header(fmt.Sprintf("%s Info: %s", res.Type, res.Name)))

	metaRows := make([]ui.KV, 0, 5)
	if res.Artist != "" {
		metaRows = append(metaRows, ui.KV{Label: "Artist", Value: res.Artist})
	}
	if res.Album != "" {
		metaRows = append(metaRows, ui.KV{Label: "Album", Value: res.Album})
	}
	if res.DurationSec > 0 {
		min := res.DurationSec / 60
		sec := res.DurationSec % 60
		metaRows = append(metaRows, ui.KV{Label: "Duration", Value: fmt.Sprintf("%d:%02d", min, sec)})
	}
	if res.MBID != "" {
		metaRows = append(metaRows, ui.KV{Label: "MBID", Value: res.MBID})
	}
	if len(res.AliasVariants) > 0 {
		metaRows = append(metaRows, ui.KV{Label: "Merged Aliases", Value: strings.Join(res.AliasVariants, ", ")})
	}

	if len(metaRows) > 0 {
		fmt.Println(ui.SectionHeading("Local Metadata"))
		fmt.Println(ui.KeyValues(metaRows))
		fmt.Println()
	}

	fmt.Println(ui.SectionHeading("Your Statistics"))
	statRows := []ui.KV{
		{Label: "Period", Value: periodLabel},
		{Label: "Your Plays", Value: fmt.Sprintf("%s scrobbles", formatNumber(res.UserPlaycount)), Highlight: res.UserPlaycount > 0},
	}

	if res.UserPlaycount > 0 {
		if res.RankOverall > 0 {
			rankVal := fmt.Sprintf("#%s overall", formatNumber(res.RankOverall))
			if res.Type == "Track" && res.RankInArtist > 0 && res.Artist != "" {
				rankVal += fmt.Sprintf("  |  #%s in %s", formatNumber(res.RankInArtist), res.Artist)
			}
			statRows = append(statRows, ui.KV{Label: "Library Rank", Value: rankVal})
		}
		if res.Type == "Track" || res.Type == "Artist" {
			ptVal := "- (duration unset)"
			if res.TotalPlaytimeSec > 0 {
				ptVal = formatTotalPlaytime(res.TotalPlaytimeSec)
				if res.Type == "Artist" && res.PlaytimeTracksTotal > 0 && res.PlaytimeTracksWithDur < res.PlaytimeTracksTotal {
					ptVal += fmt.Sprintf(" (from %d/%d tracks)", res.PlaytimeTracksWithDur, res.PlaytimeTracksTotal)
				}
			}
			statRows = append(statRows, ui.KV{Label: "Total Playtime", Value: ptVal})
		}

		statRows = append(statRows,
			ui.KV{
				Label: "Share Ratio",
				Value: fmt.Sprintf("%.2f%% of total library (%s scrobbles)", res.ShareRatio, formatNumber(res.TotalLibrary)),
			},
			ui.KV{
				Label: "Active Days",
				Value: formatNumber(res.ActiveDays),
			},
			ui.KV{
				Label: "Resolved",
				Value: fmt.Sprintf("%s / %s linked", formatNumber(res.ResolvedCount), formatNumber(res.UserPlaycount)),
			},
			ui.KV{
				Label: "First Heard",
				Value: res.FirstHeard.Format("2006-01-02 15:04"),
			},
			ui.KV{
				Label: "Last Heard",
				Value: res.LastHeard.Format("2006-01-02 15:04"),
			},
		)

		if res.AvgIntervalDays > 0 {
			overdueVal := fmt.Sprintf("%.2f (on schedule)", res.OverdueScore)
			if res.OverdueRatio > 1.0 {
				overdueVal = fmt.Sprintf("%.2f (%.1fx avg interval)", res.OverdueScore, res.OverdueRatio)
			}
			statRows = append(statRows, ui.KV{
				Label:     "Overdue Score",
				Value:     overdueVal,
				Highlight: res.OverdueScore >= 0.50,
			})
		}

		fmt.Println(ui.KeyValues(statRows))

		if res.UnresolvedCount > 0 {
			fmt.Println()
			fmt.Println(ui.Tip(fmt.Sprintf("%s scrobble(s) are unlinked. Run 'scrobbles resolve' to enrich local metadata.",
				formatNumber(res.UnresolvedCount))))
		}
	} else {
		fmt.Println(ui.KeyValues(statRows))
		fmt.Println(ui.Empty("Status        : Never played in your local database."))
	}

	return nil
}
