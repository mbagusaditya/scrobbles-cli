package cmd

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/mbagusaditya/scrobbles-cli/internal/output"
	"github.com/mbagusaditya/scrobbles-cli/internal/service"
	"github.com/mbagusaditya/scrobbles-cli/internal/ui"
)

var dailyDate string

type dailySnapshotJSON struct {
	Year      int    `json:"year"`
	Plays     int    `json:"plays"`
	TopTrack  string `json:"top_track,omitempty"`
	TopArtist string `json:"top_artist,omitempty"`
	TopCount  int    `json:"top_count,omitempty"`
}

type dailyDiscoveryJSON struct {
	Name       string `json:"name"`
	Artist     string `json:"artist,omitempty"`
	FirstPlay  string `json:"first_play"`
	YearsAgo   int    `json:"years_ago"`
	TotalPlays int    `json:"total_plays"`
}

type dailyJSONResponse struct {
	ReferenceYear     int                  `json:"reference_year"`
	Date              string               `json:"date"`
	Snapshots         []dailySnapshotJSON  `json:"snapshots"`
	ArtistDiscoveries []dailyDiscoveryJSON `json:"artist_discoveries"`
	TrackDiscoveries  []dailyDiscoveryJSON `json:"track_discoveries"`
}

var dailyCmd = &cobra.Command{
	Use:   "daily",
	Short: "Show On This Day playback snapshots and discovery birthdays",
	Long: `Surface tracks and artists whose very first play occurred on today's
calendar month and day (MM-DD) in prior years, alongside historical On This Day
playback snapshots. Use --date MM-DD or --date YYYY-MM-DD to inspect another date.`,
	Args: cobra.NoArgs,
	RunE: runDaily,
}

func init() {
	rootCmd.AddCommand(dailyCmd)
	dailyCmd.Flags().StringVar(&dailyDate, "date", "", "Target calendar date (format: MM-DD or YYYY-MM-DD; default: today)")
}

func runDaily(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()
	format := getOutputFormat()
	if format == output.FormatCSV {
		return output.UnsupportedCSVError("daily")
	}

	now := time.Now()
	refYear, month, day, err := service.ParseDailyDate(dailyDate, now)
	if err != nil {
		return err
	}

	dailySvc, err := app.DailyService()
	if err != nil {
		return humanizeError(err)
	}

	res, err := dailySvc.GetDaily(ctx, refYear, month, day, now.Location())
	if err != nil {
		return humanizeError(err)
	}

	dateLabel := fmt.Sprintf("%s %d", month.String(), day)

	if format == output.FormatJSON {
		snaps := make([]dailySnapshotJSON, 0, len(res.Snapshots))
		for _, s := range res.Snapshots {
			snaps = append(snaps, dailySnapshotJSON{
				Year:      s.Year,
				Plays:     s.Plays,
				TopTrack:  s.TopTrack,
				TopArtist: s.TopArtist,
				TopCount:  s.TopCount,
			})
		}
		artists := make([]dailyDiscoveryJSON, 0, len(res.ArtistDiscoveries))
		for _, d := range res.ArtistDiscoveries {
			artists = append(artists, dailyDiscoveryJSON{
				Name:       d.Name,
				FirstPlay:  d.FirstPlay.Format(time.RFC3339),
				YearsAgo:   d.YearsAgo,
				TotalPlays: d.TotalPlays,
			})
		}
		tracks := make([]dailyDiscoveryJSON, 0, len(res.TrackDiscoveries))
		for _, d := range res.TrackDiscoveries {
			tracks = append(tracks, dailyDiscoveryJSON{
				Name:       d.Name,
				Artist:     d.Detail,
				FirstPlay:  d.FirstPlay.Format(time.RFC3339),
				YearsAgo:   d.YearsAgo,
				TotalPlays: d.TotalPlays,
			})
		}
		p := &output.Period{Label: dateLabel}
		return output.WriteEnvelope(os.Stdout, "daily", p, dailyJSONResponse{
			ReferenceYear:     refYear,
			Date:              fmt.Sprintf("%02d-%02d", int(month), day),
			Snapshots:         snaps,
			ArtistDiscoveries: artists,
			TrackDiscoveries:  tracks,
		})
	}

	fmt.Println(ui.Header(fmt.Sprintf("On This Day (%s)", dateLabel)))

	hasAny := len(res.TrackDiscoveries) > 0 || len(res.ArtistDiscoveries) > 0 || len(res.Snapshots) > 0
	if !hasAny {
		fmt.Println(ui.Empty(fmt.Sprintf("No prior-year history found for %s (before %d).", dateLabel, refYear)))
		return nil
	}

	if len(res.Snapshots) > 0 {
		fmt.Println(ui.SectionHeading("Historical Snapshots"))
		tbl := ui.NewTable(
			ui.Column{Header: "Year", Align: ui.AlignRight},
			ui.Column{Header: "Plays", Align: ui.AlignRight},
			ui.Column{Header: "Top Track", Align: ui.AlignLeft, MaxW: 40},
			ui.Column{Header: "Artist", Align: ui.AlignLeft, MaxW: 25},
		)
		for _, snap := range res.Snapshots {
			topTrack := snap.TopTrack
			if topTrack == "" {
				topTrack = "-"
			} else if snap.TopCount > 0 {
				topTrack = fmt.Sprintf("%s (%d)", snap.TopTrack, snap.TopCount)
			}
			artist := snap.TopArtist
			if artist == "" {
				artist = "-"
			}
			tbl.AddRow(strconv.Itoa(snap.Year), formatNumber(snap.Plays), topTrack, artist)
		}
		fmt.Println(tbl.String())
		fmt.Println()
	}

	if len(res.ArtistDiscoveries) > 0 {
		fmt.Println(ui.SectionHeading("Artist Discovery Birthdays"))
		tbl := ui.NewTable(
			ui.Column{Header: "Artist", Align: ui.AlignLeft, MaxW: 35},
			ui.Column{Header: "First Played", Align: ui.AlignLeft},
			ui.Column{Header: "Age", Align: ui.AlignRight},
			ui.Column{Header: "Total Plays", Align: ui.AlignRight},
		)
		for _, d := range res.ArtistDiscoveries {
			tbl.AddRow(
				d.Name,
				d.FirstPlay.Format("2006-01-02"),
				formatYearsAgo(d.YearsAgo),
				formatNumber(d.TotalPlays),
			)
		}
		fmt.Println(tbl.String())
		fmt.Println()
	}

	if len(res.TrackDiscoveries) > 0 {
		fmt.Println(ui.SectionHeading("Track Discovery Birthdays"))
		tbl := ui.NewTable(
			ui.Column{Header: "Track", Align: ui.AlignLeft, MaxW: 40},
			ui.Column{Header: "Artist", Align: ui.AlignLeft, MaxW: 25},
			ui.Column{Header: "First Played", Align: ui.AlignLeft},
			ui.Column{Header: "Age", Align: ui.AlignRight},
			ui.Column{Header: "Total Plays", Align: ui.AlignRight},
		)
		for _, d := range res.TrackDiscoveries {
			tbl.AddRow(
				d.Name,
				d.Detail,
				d.FirstPlay.Format("2006-01-02"),
				formatYearsAgo(d.YearsAgo),
				formatNumber(d.TotalPlays),
			)
		}
		fmt.Println(tbl.String())
	}

	return nil
}

func formatYearsAgo(years int) string {
	if years == 1 {
		return "1 yr ago"
	}
	return fmt.Sprintf("%d yrs ago", years)
}
