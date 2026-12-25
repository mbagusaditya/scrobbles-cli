package cmd

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/output"
	"github.com/mbagusaditya/scrobbles-cli/internal/period"
	"github.com/mbagusaditya/scrobbles-cli/internal/ui"
)

var (
	diversityDate      string
	diversityFrom      string
	diversityTo        string
	diversityDay       bool
	diversityWeek      bool
	diversityMonth     bool
	diversityYear      bool
	diversityYesterday bool
	diversityLastWeek  bool
	diversityLastMonth bool
	diversityLastYear  bool
	diversityLimit     int
	diversityCompare   bool
	diversityCopy      bool
)

type diversityJSONResponse struct {
	Diversity  *model.DiversityResult `json:"diversity"`
	ComparedTo *output.Period         `json:"compared_to,omitempty"`
	Previous   *model.DiversityResult `json:"previous,omitempty"`
}

var diversityCmd = &cobra.Command{
	Use:   "diversity",
	Short: "Analyze listening diversity, concentration, and discovery rate",
	Long: `Measure how varied vs. repetitive your listening habits are in a given period:
unique-to-total ratios (tracks & artists), top-1 artist concentration, and first-ever
discoveries (tracks & artists never heard before this period).`,
	Args: cobra.NoArgs,
	RunE: runDiversity,
}

func init() {
	rootCmd.AddCommand(diversityCmd)

	diversityCmd.Flags().StringVar(&diversityDate, "date", "", "Date range builder (e.g., \"2026-05\", \"2026-05-01 +5d\", \"yesterday\")")
	diversityCmd.Flags().StringVar(&diversityFrom, "from", "", "Start date boundary (format: YYYY-MM-DD)")
	diversityCmd.Flags().StringVar(&diversityTo, "to", "", "End date boundary (format: YYYY-MM-DD)")
	diversityCmd.Flags().BoolVar(&diversityDay, "day", false, "Today's diversity")
	diversityCmd.Flags().BoolVar(&diversityWeek, "week", false, "Last 7 days diversity")
	diversityCmd.Flags().BoolVar(&diversityMonth, "month", false, "Current month diversity")
	diversityCmd.Flags().BoolVar(&diversityYear, "year", false, "Current year diversity")
	diversityCmd.Flags().BoolVar(&diversityYesterday, "yesterday", false, "Yesterday's diversity")
	diversityCmd.Flags().BoolVar(&diversityLastWeek, "last-week", false, "Previous 7-day period diversity")
	diversityCmd.Flags().BoolVar(&diversityLastMonth, "last-month", false, "Previous calendar month diversity")
	diversityCmd.Flags().BoolVar(&diversityLastYear, "last-year", false, "Previous calendar year diversity")
	diversityCmd.Flags().IntVarP(&diversityLimit, "limit", "n", 5, "Maximum number of top new discoveries to show")
	diversityCmd.Flags().BoolVar(&diversityCompare, "compare", false, "Compare metrics against the immediately preceding equivalent period")
	diversityCmd.Flags().BoolVar(&diversityCopy, "copy", false, "Copy the generated diversity report to clipboard")
}

func runDiversity(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()
	format := getOutputFormat()
	if format == output.FormatCSV {
		return output.UnsupportedCSVError("diversity")
	}

	limit := normalizeLimit(diversityLimit, 5, 50)

	fromTime, toTime, periodLabel, err := period.ParseRange(period.Options{
		Date:      diversityDate,
		From:      diversityFrom,
		To:        diversityTo,
		Day:       diversityDay,
		Week:      diversityWeek,
		Month:     diversityMonth,
		Year:      diversityYear,
		Yesterday: diversityYesterday,
		LastWeek:  diversityLastWeek,
		LastMonth: diversityLastMonth,
		LastYear:  diversityLastYear,
	})
	if err != nil {
		return err
	}

	var prevFrom, prevTo time.Time
	var prevLabel string
	if diversityCompare {
		prevFrom, prevTo, prevLabel, err = period.PreviousRange(fromTime, toTime)
		if err != nil {
			return err
		}
	}

	svc, err := app.DiversityService()
	if err != nil {
		return humanizeError(err)
	}

	res, err := svc.GetDiversity(ctx, model.DiversityFilter{
		From:  fromTime,
		To:    toTime,
		Limit: limit,
	})
	if err != nil {
		return humanizeError(err)
	}
	res.PeriodLabel = periodLabel

	var prevRes *model.DiversityResult
	if diversityCompare {
		prevRes, err = svc.GetDiversity(ctx, model.DiversityFilter{
			From:  prevFrom,
			To:    prevTo,
			Limit: limit,
		})
		if err != nil {
			return humanizeError(err)
		}
		prevRes.PeriodLabel = prevLabel
	}

	var outBuf bytes.Buffer
	outWriter := io.Writer(os.Stdout)
	if diversityCopy {
		outWriter = io.MultiWriter(os.Stdout, &outBuf)
	}

	if format == output.FormatJSON {
		p := &output.Period{Label: periodLabel}
		if !fromTime.IsZero() {
			p.From = fromTime.Format(time.RFC3339)
		}
		if !toTime.IsZero() {
			p.To = toTime.Format(time.RFC3339)
		}
		resp := diversityJSONResponse{Diversity: res}
		if diversityCompare && prevRes != nil {
			resp.ComparedTo = &output.Period{
				Label: prevLabel,
				From:  prevFrom.Format(time.RFC3339),
				To:    prevTo.Format(time.RFC3339),
			}
			resp.Previous = prevRes
		}
		if err := output.WriteEnvelope(outWriter, "diversity", p, resp); err != nil {
			return err
		}
		if diversityCopy {
			return copyOutput(outBuf.String(), "diversity report", false)
		}
		return nil
	}

	fmt.Fprintln(outWriter, ui.Header(fmt.Sprintf("Listening Diversity (%s)", periodLabel)))
	if diversityCompare {
		fmt.Fprintln(outWriter, ui.StatusLine("Compared To", prevLabel, ui.StatusNeutral))
		fmt.Fprintln(outWriter)
	}

	if res.TotalScrobbles == 0 {
		fmt.Fprintln(outWriter, ui.Empty("No scrobble records found for this period."))
		if diversityCopy {
			return copyOutput(outBuf.String(), "diversity report", true)
		}
		return nil
	}

	trackDivVal := fmt.Sprintf("%.2f%% (%s / %s plays)",
		res.TrackDiversityPct, formatNumber(res.UniqueTracks), formatNumber(res.TotalScrobbles))
	artistDivVal := fmt.Sprintf("%.2f%% (%s / %s plays)",
		res.ArtistDiversityPct, formatNumber(res.UniqueArtists), formatNumber(res.TotalScrobbles))
	topShareVal := fmt.Sprintf("%.2f%% (%s, %s plays)",
		res.TopArtistSharePct, res.TopArtistName, formatNumber(res.TopArtistPlays))

	if prevRes != nil {
		trackDivVal += " " + formatDeltaPct(res.TrackDiversityPct, prevRes.TrackDiversityPct)
		artistDivVal += " " + formatDeltaPct(res.ArtistDiversityPct, prevRes.ArtistDiversityPct)
		topShareVal += " " + formatDeltaPct(res.TopArtistSharePct, prevRes.TopArtistSharePct)
	}

	rows := []ui.KV{
		{Label: "Track Diversity", Value: trackDivVal, Highlight: true},
		{Label: "Artist Diversity", Value: artistDivVal},
		{Label: "Top-1 Artist Share", Value: topShareVal},
	}

	if !res.IsAllTime {
		newArtistsVal := fmt.Sprintf("%s (%.1f%% of unique artists)", formatNumber(res.NewArtists), res.NewArtistsPct)
		newTracksVal := fmt.Sprintf("%s (%.1f%% of unique tracks)", formatNumber(res.NewTracks), res.NewTracksPct)
		if prevRes != nil {
			newArtistsVal += " " + formatDeltaPct(float64(res.NewArtists), float64(prevRes.NewArtists))
			newTracksVal += " " + formatDeltaPct(float64(res.NewTracks), float64(prevRes.NewTracks))
		}
		rows = append(rows,
			ui.KV{Label: "New Artists", Value: newArtistsVal},
			ui.KV{Label: "New Tracks", Value: newTracksVal},
		)
	}

	fmt.Fprintln(outWriter, ui.SectionHeading("Overview"))
	fmt.Fprintln(outWriter, ui.KeyValues(rows))

	if len(res.TopNewArtists) > 0 {
		fmt.Fprintln(outWriter)
		fmt.Fprintln(outWriter, ui.SectionHeading(fmt.Sprintf("Top New Artists (showing %d of %d)", len(res.TopNewArtists), res.NewArtists)))
		tbl := ui.NewTable(
			ui.Column{Header: "#", Align: ui.AlignRight},
			ui.Column{Header: "Artist", Align: ui.AlignLeft, MaxW: 40},
			ui.Column{Header: "First Heard", Align: ui.AlignLeft},
			ui.Column{Header: "All-Time Plays", Align: ui.AlignRight},
		)
		for i, d := range res.TopNewArtists {
			tbl.AddRow(
				strconv.Itoa(i+1),
				d.Name,
				d.FirstHeard.Format("2006-01-02 15:04"),
				formatNumber(d.TotalPlays),
			)
		}
		fmt.Fprintln(outWriter, tbl.String())
	}

	if len(res.TopNewTracks) > 0 {
		fmt.Fprintln(outWriter)
		fmt.Fprintln(outWriter, ui.SectionHeading(fmt.Sprintf("Top New Tracks (showing %d of %d)", len(res.TopNewTracks), res.NewTracks)))
		tbl := ui.NewTable(
			ui.Column{Header: "#", Align: ui.AlignRight},
			ui.Column{Header: "Track", Align: ui.AlignLeft, MaxW: 38},
			ui.Column{Header: "Artist", Align: ui.AlignLeft, MaxW: 25},
			ui.Column{Header: "First Heard", Align: ui.AlignLeft},
			ui.Column{Header: "All-Time Plays", Align: ui.AlignRight},
		)
		for i, d := range res.TopNewTracks {
			tbl.AddRow(
				strconv.Itoa(i+1),
				d.Name,
				d.Artist,
				d.FirstHeard.Format("2006-01-02 15:04"),
				formatNumber(d.TotalPlays),
			)
		}
		fmt.Fprintln(outWriter, tbl.String())
	}

	if diversityCopy {
		return copyOutput(outBuf.String(), "diversity report", true)
	}
	return nil
}
