package cmd

import (
	"fmt"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/period"
	"github.com/mbagusaditya/scrobbles-cli/internal/ui"
)

var (
	syncDate      string
	syncFrom      string
	syncTo        string
	syncDay       bool
	syncWeek      bool
	syncMonth     bool
	syncYesterday bool
	syncLastWeek  bool
	syncLastMonth bool
)

var syncCmd = &cobra.Command{
	Use:   "sync",
	Short: "Sync scrobble history from the active provider into local SQLite",
	Long: `Fetch music scrobbles from the configured provider (ListenBrainz, teal.fm, Rocksky, or Last.fm)
and store them in the local SQLite database.
Supports --date builder (e.g., --date 2026-05, --date "2026-05-01 +5d", or --date 2026-05-01+5d),
--from/--to ranges, and relative presets (--day, --week, --month, --yesterday, --last-week, --last-month).
Without flags, it syncs from your last recorded scrobble through the end of today (falling back to today if the DB is empty).`,
	Args: cobra.NoArgs,
	RunE: runSync,
}

type spinner struct {
	message string
	stop    chan struct{}
	done    chan struct{}
	once    sync.Once
}

func startSpinner(msg string) *spinner {
	s := &spinner{
		message: msg,
		stop:    make(chan struct{}),
		done:    make(chan struct{}),
	}

	frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

	go func() {
		defer close(s.done)
		i := 0
		for {
			select {
			case <-s.stop:
				fmt.Print("\r\033[K")
				return
			default:
				fmt.Printf("\r%s %s", ui.Highlight.Render(frames[i%len(frames)]), ui.Muted.Render(s.message))
				i++
				time.Sleep(80 * time.Millisecond)
			}
		}
	}()

	return s
}

func (s *spinner) stopSpinner() {
	if s == nil {
		return
	}
	s.once.Do(func() {
		close(s.stop)
		<-s.done
	})
}

func init() {
	rootCmd.AddCommand(syncCmd)

	syncCmd.Flags().StringVar(&syncDate, "date", "", "Date range builder (e.g., \"2026-05\", \"2026-05-01 +5d\", \"yesterday\")")
	syncCmd.Flags().StringVar(&syncFrom, "from", "", "Start date boundary (format: YYYY-MM-DD)")
	syncCmd.Flags().StringVar(&syncTo, "to", "", "End date boundary (format: YYYY-MM-DD)")
	syncCmd.Flags().BoolVar(&syncDay, "day", false, "Sync full current day")
	syncCmd.Flags().BoolVar(&syncWeek, "week", false, "Sync the last 7 days")
	syncCmd.Flags().BoolVar(&syncMonth, "month", false, "Sync the current month (since the 1st)")
	syncCmd.Flags().BoolVar(&syncYesterday, "yesterday", false, "Sync full previous day")
	syncCmd.Flags().BoolVar(&syncLastWeek, "last-week", false, "Sync the previous 7-day period ending yesterday")
	syncCmd.Flags().BoolVar(&syncLastMonth, "last-month", false, "Sync the full previous calendar month")
}

func runSync(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()

	fromTime, toTime, _, err := period.ParseRange(period.Options{
		Date:      syncDate,
		From:      syncFrom,
		To:        syncTo,
		Day:       syncDay,
		Week:      syncWeek,
		Month:     syncMonth,
		Yesterday: syncYesterday,
		LastWeek:  syncLastWeek,
		LastMonth: syncLastMonth,
	})
	if err != nil {
		return err
	}

	scrobbleSvc, err := app.ScrobbleService()
	if err != nil {
		return humanizeError(err)
	}

	now := time.Now()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	todayEnd := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 0, time.Local)

	rangeNote := ""
	if fromTime.IsZero() && toTime.IsZero() {
		lastPlayed, err := scrobbleSvc.LastPlayedAt(ctx)
		if err != nil {
			return humanizeError(err)
		}
		if !lastPlayed.IsZero() {
			fromTime = lastPlayed.In(time.Local)
			rangeNote = " (since last played)"
		} else {
			fromTime = todayStart
			rangeNote = " (today; DB empty)"
		}
		toTime = todayEnd
	} else if !fromTime.IsZero() && toTime.IsZero() {
		toTime = todayEnd
	}

	sourceName := scrobbleSvc.ProviderName()
	fmt.Println(ui.Header("Scrobble Sync"))
	fmt.Println(ui.StatusLine("Source", sourceName, ui.StatusNeutral))
	fmt.Println(ui.StatusLine("Range", fmt.Sprintf("%s to %s%s",
		fromTime.Format("2006-01-02 15:04:05"),
		toTime.Format("2006-01-02 15:04:05"),
		rangeNote,
	), ui.StatusNeutral))
	fmt.Println()

	sp := startSpinner(fmt.Sprintf("Contacting %s API...", sourceName))
	defer func() {
		sp.stopSpinner()
	}()

	onProgress := func(p model.PageProgress) {
		sp.stopSpinner()

		if p.TotalPages > 0 {
			fmt.Printf("  %s Fetched: %s  %s  Inserted: %s  %s  Skipped: %s\n",
				ui.BadgeTag(fmt.Sprintf("Page %d/%d", p.Page, p.TotalPages)),
				ui.Value.Render(formatNumber(p.Fetched)),
				ui.Muted.Render("|"),
				ui.Success.Render(formatNumber(p.Inserted)),
				ui.Muted.Render("|"),
				ui.Muted.Render(formatNumber(p.Skipped)),
			)
			if p.Page < p.TotalPages {
				sp = startSpinner(fmt.Sprintf("Fetching page %d/%d...", p.Page+1, p.TotalPages))
			}
		} else {
			fmt.Printf("  %s Fetched: %s  %s  Inserted: %s  %s  Skipped: %s\n",
				ui.BadgeTag(fmt.Sprintf("Page %d", p.Page)),
				ui.Value.Render(formatNumber(p.Fetched)),
				ui.Muted.Render("|"),
				ui.Success.Render(formatNumber(p.Inserted)),
				ui.Muted.Render("|"),
				ui.Muted.Render(formatNumber(p.Skipped)),
			)
			sp = startSpinner(fmt.Sprintf("Fetching page %d...", p.Page+1))
		}
	}

	result, err := scrobbleSvc.FetchRange(ctx, fromTime, toTime, onProgress)
	sp.stopSpinner()

	if err != nil {
		if result != nil && (result.Inserted > 0 || result.Skipped > 0) {
			fmt.Println()
			fmt.Println(ui.Warning.Render("Sync interrupted due to an error."))
			fmt.Println(ui.StatusLine("Partial Progress",
				fmt.Sprintf("Inserted: %s, Skipped: %s", formatNumber(result.Inserted), formatNumber(result.Skipped)),
				ui.StatusWarning,
			))
		}
		return humanizeError(err)
	}

	fmt.Println()
	fmt.Println(ui.Success.Render("Sync completed!"))
	fmt.Println(ui.KeyValues([]ui.KV{
		{Label: "Total Fetched", Value: formatNumber(result.Fetched)},
		{Label: "Total Inserted", Value: formatNumber(result.Inserted), Highlight: result.Inserted > 0},
		{Label: "Total Duplicate", Value: formatNumber(result.Skipped)},
	}))

	return nil
}
