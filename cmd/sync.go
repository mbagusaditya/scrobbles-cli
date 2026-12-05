package cmd

import (
	"fmt"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
)

var (
	syncFrom  string
	syncTo    string
	syncDay   bool
	syncWeek  bool
	syncMonth bool
)

var syncCmd = &cobra.Command{
	Use:   "sync",
	Short: "Sync scrobble history from the active provider into local SQLite",
	Long: `Fetch music scrobbles from the configured provider (ListenBrainz, teal.fm, or Last.fm)
and store them in the local SQLite database.
Supports --from and --to date range filters as well as --day, --week, and --month presets.
Without flags, it syncs the full current day by default.`,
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
				fmt.Printf("\r%s %s", frames[i%len(frames)], s.message)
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

	syncCmd.Flags().StringVar(&syncFrom, "from", "", "Start date boundary (format: YYYY-MM-DD)")
	syncCmd.Flags().StringVar(&syncTo, "to", "", "End date boundary (format: YYYY-MM-DD)")
	syncCmd.Flags().BoolVar(&syncDay, "day", false, "Sync full current day")
	syncCmd.Flags().BoolVar(&syncWeek, "week", false, "Sync the last 7 days")
	syncCmd.Flags().BoolVar(&syncMonth, "month", false, "Sync the current month (since the 1st)")
}

func runSync(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()

	fromTime, toTime, _, err := parsePeriodRange(syncFrom, syncTo, syncDay, syncWeek, syncMonth, false)
	if err != nil {
		return err
	}

	now := time.Now()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	todayEnd := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 0, time.Local)

	if fromTime.IsZero() && toTime.IsZero() {
		fromTime = todayStart
		toTime = todayEnd
	} else if !fromTime.IsZero() && toTime.IsZero() {
		toTime = todayEnd
	}

	scrobbleSvc, err := app.ScrobbleService()
	if err != nil {
		return humanizeError(err)
	}

	sourceName := scrobbleSvc.ProviderName()
	fmt.Printf("Starting scrobble sync (source: %s)...\n", sourceName)
	if fromTime.IsZero() {
		fmt.Printf("Range: [Last scrobble in DB] to %s\n\n", toTime.Format("2006-01-02 15:04:05"))
	} else {
		fmt.Printf("Range: %s to %s\n\n", fromTime.Format("2006-01-02 15:04:05"), toTime.Format("2006-01-02 15:04:05"))
	}

	sp := startSpinner(fmt.Sprintf("Contacting %s API...", sourceName))
	defer func() {
		sp.stopSpinner()
	}()

	onProgress := func(p model.PageProgress) {
		sp.stopSpinner()

		if p.TotalPages > 0 {
			fmt.Printf("[Page %d/%d] Fetched: %d | Inserted: %d | Skipped: %d\n",
				p.Page, p.TotalPages, p.Fetched, p.Inserted, p.Skipped)
			if p.Page < p.TotalPages {
				sp = startSpinner(fmt.Sprintf("Fetching page %d/%d...", p.Page+1, p.TotalPages))
			}
		} else {
			fmt.Printf("[Page %d] Fetched: %d | Inserted: %d | Skipped: %d\n",
				p.Page, p.Fetched, p.Inserted, p.Skipped)
			sp = startSpinner(fmt.Sprintf("Fetching page %d...", p.Page+1))
		}
	}

	result, err := scrobbleSvc.FetchRange(ctx, fromTime, toTime, onProgress)
	sp.stopSpinner()

	if err != nil {
		if result != nil && (result.Inserted > 0 || result.Skipped > 0) {
			fmt.Printf("\n⚠️  Sync interrupted due to an error:\n")
			fmt.Printf("Partial progress saved -> Inserted: %d, Skipped: %d\n", result.Inserted, result.Skipped)
		}
		return humanizeError(err)
	}

	fmt.Println("\nSync completed!")
	fmt.Printf("Total Fetched   : %s\n", formatNumber(result.Fetched))
	fmt.Printf("Total Inserted  : %s\n", formatNumber(result.Inserted))
	fmt.Printf("Total Duplicate : %s\n", formatNumber(result.Skipped))

	return nil
}
