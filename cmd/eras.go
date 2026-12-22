package cmd

import (
	"bytes"
	"fmt"
	"io"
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
	erasBy       string
	erasMinPlays int
	erasTop      int
	erasDate     string
	erasFrom     string
	erasTo       string
	erasCopy     bool
)

var erasCmd = &cobra.Command{
	Use:   "eras",
	Short: "Detect chronological listening eras based on top-track shifts",
	Long: `Automatically group your listening history into contiguous eras by comparing
top-5 track overlap between consecutive months or weeks. Shows each era's
date range, top artist, top tracks, and signature (over-indexed) tracks.`,
	RunE: runEras,
}

func init() {
	rootCmd.AddCommand(erasCmd)

	erasCmd.Flags().StringVar(&erasBy, "by", "month", "Period granularity for era detection (month or week)")
	erasCmd.Flags().IntVar(&erasMinPlays, "min-plays", 0, "Ignore periods with fewer plays than this threshold")
	erasCmd.Flags().IntVar(&erasTop, "top", 3, "Number of top and signature tracks to show per era")
	erasCmd.Flags().StringVar(&erasDate, "date", "", "Date range builder (e.g., \"2025\", \"2025-01 +6m\")")
	erasCmd.Flags().StringVar(&erasFrom, "from", "", "Start date boundary (format: YYYY-MM-DD)")
	erasCmd.Flags().StringVar(&erasTo, "to", "", "End date boundary (format: YYYY-MM-DD)")
	erasCmd.Flags().BoolVar(&erasCopy, "copy", false, "Copy the generated eras report (JSON or plain text) to clipboard")
}

func runEras(cmd *cobra.Command, args []string) error {
	format := getOutputFormat()
	if format == output.FormatCSV {
		return output.UnsupportedCSVError("eras")
	}

	gran := model.EraGranularity(strings.ToLower(strings.TrimSpace(erasBy)))
	if gran != model.EraByMonth && gran != model.EraByWeek {
		return fmt.Errorf("invalid --by value %q (expected month or week)", erasBy)
	}
	if erasMinPlays < 0 {
		return fmt.Errorf("invalid --min-plays value %d (must be >= 0)", erasMinPlays)
	}
	if erasTop <= 0 {
		return fmt.Errorf("invalid --top value %d (must be >= 1)", erasTop)
	}

	fromTime, toTime, periodLabel, err := period.ParseRange(period.Options{
		Date: erasDate,
		From: erasFrom,
		To:   erasTo,
	})
	if err != nil {
		return err
	}

	svc, err := app.ErasService()
	if err != nil {
		return humanizeError(err)
	}

	res, err := svc.DetectEras(cmd.Context(), model.EraFilter{
		From:        fromTime,
		To:          toTime,
		Granularity: gran,
		MinPlays:    erasMinPlays,
		Top:         erasTop,
	})
	if err != nil {
		return humanizeError(err)
	}

	var outBuf bytes.Buffer
	if format == output.FormatJSON {
		var outWriter io.Writer = os.Stdout
		if erasCopy {
			outWriter = io.MultiWriter(os.Stdout, &outBuf)
		}
		var p *output.Period
		if !fromTime.IsZero() || !toTime.IsZero() {
			p = &output.Period{Label: periodLabel}
			if !fromTime.IsZero() {
				p.From = fromTime.Format(time.RFC3339)
			}
			if !toTime.IsZero() {
				p.To = toTime.Format(time.RFC3339)
			}
		}
		if err := output.WriteEnvelope(outWriter, "eras", p, res); err != nil {
			return err
		}
	} else {
		renderErasText(os.Stdout, res)
		if erasCopy {
			renderErasPlain(&outBuf, res)
		}
	}

	if erasCopy {
		if err := copyToClipboard(outBuf.String()); err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, ui.Success.Render("✓ Copied listening eras report to clipboard."))
	}

	return nil
}

func renderErasText(w io.Writer, res *model.ErasResult) {
	if len(res.Eras) == 0 {
		fmt.Fprintln(w, ui.Header("Listening Eras"))
		fmt.Fprintln(w, ui.Empty("No listening eras found matching the current filters."))
		return
	}

	periodWord := "month"
	if res.Granularity == model.EraByWeek {
		periodWord = "week"
	}

	tiles := []string{
		ui.StatTile("Detected Eras", formatNumber(len(res.Eras)), 18),
		ui.StatTile("Analyzed Periods", fmt.Sprintf("%s %s", formatNumber(res.PeriodCount), pluralize(periodWord, res.PeriodCount)), 20),
		ui.StatTile("Total Scrobbles", formatNumber(res.TotalPlays), 20),
	}
	subtitle := fmt.Sprintf("grouped by %s", res.Granularity)
	if res.SkippedCount > 0 {
		tiles = append(tiles, ui.StatTile("Skipped Periods", fmt.Sprintf("%s (< %s)", formatNumber(res.SkippedCount), formatNumber(res.MinPlays)), 20))
	}
	fmt.Fprintln(w, ui.HeroCard("Listening Eras", subtitle, tiles))
	fmt.Fprintln(w)

	for _, era := range res.Eras {
		rangeLabel := era.StartLabel
		if era.EndLabel != era.StartLabel {
			rangeLabel = fmt.Sprintf("%s – %s", era.StartLabel, era.EndLabel)
		}
		title := fmt.Sprintf("Era %d: %s (%d %s)", era.Index, rangeLabel, era.PeriodCount, pluralize(periodWord, era.PeriodCount))

		// Shared max visual width so '—' aligns cleanly across both sections inside the card.
		maxTitle := ui.MaxVisualWidth(len(era.TopTracks), func(i int) string {
			return era.TopTracks[i].Title
		})
		if sigMax := ui.MaxVisualWidth(len(era.SignatureTracks), func(i int) string {
			return era.SignatureTracks[i].Title
		}); sigMax > maxTitle {
			maxTitle = sigMax
		}

		var b strings.Builder
		b.WriteString(ui.KeyValues([]ui.KV{
			{Label: "Plays", Value: formatNumber(era.TotalPlays), Highlight: true},
			{Label: "Top Artist", Value: fmt.Sprintf("%s (%s plays, %.1f%%)", era.TopArtist, formatNumber(era.TopArtistPlays), era.TopArtistPct)},
		}))

		if len(era.TopTracks) > 0 {
			b.WriteString("\n\n")
			b.WriteString(ui.Label.Render("Top Tracks:"))
			for i, t := range era.TopTracks {
				paddedTitle := ui.PadRight(t.Title, maxTitle)
				b.WriteString(fmt.Sprintf("\n  %d. %s — %s (%s plays, %.1f%%)",
					i+1,
					ui.Highlight.Render(paddedTitle),
					ui.Value.Render(t.Artist),
					formatNumber(t.Plays),
					t.SharePct,
				))
			}
		}

		if len(era.SignatureTracks) > 0 {
			b.WriteString("\n\n")
			b.WriteString(ui.Label.Render("Signature Tracks (over-indexed):"))
			for i, t := range era.SignatureTracks {
				paddedTitle := ui.PadRight(t.Title, maxTitle)
				b.WriteString(fmt.Sprintf("\n  %d. %s — %s (%.1fx avg, %s plays)",
					i+1,
					ui.Highlight.Render(paddedTitle),
					ui.Value.Render(t.Artist),
					t.AllTimeLift,
					formatNumber(t.Plays),
				))
			}
		}

		fmt.Fprintln(w, ui.Card(title, b.String(), 0))
		fmt.Fprintln(w)
	}
}

func renderErasPlain(w io.Writer, res *model.ErasResult) {
	fmt.Fprintf(w, "LISTENING ERAS · grouped by %s\n", res.Granularity)
	if len(res.Eras) == 0 {
		fmt.Fprintln(w)
		fmt.Fprintln(w, "No listening eras found matching the current filters.")
		return
	}

	periodWord := "month"
	if res.Granularity == model.EraByWeek {
		periodWord = "week"
	}

	fmt.Fprintln(w)
	fmt.Fprintf(w, "Detected Eras    : %s\n", formatNumber(len(res.Eras)))
	fmt.Fprintf(w, "Analyzed Periods : %s %s\n", formatNumber(res.PeriodCount), pluralize(periodWord, res.PeriodCount))
	fmt.Fprintf(w, "Total Scrobbles  : %s\n", formatNumber(res.TotalPlays))
	if res.SkippedCount > 0 {
		fmt.Fprintf(w, "Skipped Periods  : %s (< %s plays)\n", formatNumber(res.SkippedCount), formatNumber(res.MinPlays))
	}

	for _, era := range res.Eras {
		rangeLabel := era.StartLabel
		if era.EndLabel != era.StartLabel {
			rangeLabel = fmt.Sprintf("%s – %s", era.StartLabel, era.EndLabel)
		}
		fmt.Fprintln(w)
		fmt.Fprintf(w, "Era %d: %s (%d %s)\n", era.Index, rangeLabel, era.PeriodCount, pluralize(periodWord, era.PeriodCount))
		fmt.Fprintf(w, "Plays      : %s\n", formatNumber(era.TotalPlays))
		fmt.Fprintf(w, "Top Artist : %s (%s plays, %.1f%%)\n", era.TopArtist, formatNumber(era.TopArtistPlays), era.TopArtistPct)

		if len(era.TopTracks) > 0 {
			fmt.Fprintln(w, "Top Tracks:")
			for i, t := range era.TopTracks {
				fmt.Fprintf(w, "%d. %s - %s (%s plays, %.1f%%)\n",
					i+1,
					t.Title,
					t.Artist,
					formatNumber(t.Plays),
					t.SharePct,
				)
			}
		}

		if len(era.SignatureTracks) > 0 {
			fmt.Fprintln(w, "Signature Tracks (over-indexed):")
			for i, t := range era.SignatureTracks {
				fmt.Fprintf(w, "%d. %s - %s (%.1fx avg, %s plays)\n",
					i+1,
					t.Title,
					t.Artist,
					t.AllTimeLift,
					formatNumber(t.Plays),
				)
			}
		}
	}
}

func pluralize(word string, count int) string {
	if count == 1 {
		return word
	}
	return word + "s"
}
