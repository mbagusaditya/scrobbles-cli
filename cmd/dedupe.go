package cmd

import (
	"fmt"
	"strings"
	"time"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/period"
	"github.com/mbagusaditya/scrobbles-cli/internal/service"
	"github.com/mbagusaditya/scrobbles-cli/internal/ui"
	"github.com/spf13/cobra"
)

var (
	dedupeWindowStr string
	dedupeApply     bool
	dedupeRemote    bool
	dedupeLimit     int
	dedupeArtist    string
	dedupeTitle     string
	dedupeIDs       []string
	dedupeDate      string
	dedupeFrom      string
	dedupeTo        string
)

var dedupeCmd = &cobra.Command{
	Use:   "dedupe",
	Short: "Detect and remove duplicate scrobble logs across aliases or provider drift",
	Long: `Scan scrobble_logs for duplicate plays caused by track title aliases or
cross-provider timestamp drift (e.g., ListenBrainz vs. teal.fm).

Use --ids to inspect or delete specific rows directly by ID or prefix regardless
of KEEP/REMOVE status. Runs in safe dry-run mode by default. Pass --apply to
permanently delete matched rows.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		hasIDs := len(dedupeIDs) > 0
		if hasIDs {
			if cmd.Flags().Changed("window") ||
				strings.TrimSpace(dedupeArtist) != "" ||
				strings.TrimSpace(dedupeTitle) != "" ||
				strings.TrimSpace(dedupeDate) != "" ||
				strings.TrimSpace(dedupeFrom) != "" ||
				strings.TrimSpace(dedupeTo) != "" {
				return fmt.Errorf("--ids cannot be combined with --artist, --title, --window, --date, --from, or --to")
			}
		}

		window, err := time.ParseDuration(strings.TrimSpace(dedupeWindowStr))
		if err != nil {
			return fmt.Errorf("invalid --window duration %q (examples: 0s, 15s, 30s, 2m): %w", dedupeWindowStr, err)
		}
		if window < 0 {
			return fmt.Errorf("--window must be >= 0s")
		}
		if dedupeLimit < 0 {
			return fmt.Errorf("--limit must be >= 0")
		}

		var fromPtr, toPtr *time.Time
		var periodLabel string
		if !hasIDs && (strings.TrimSpace(dedupeDate) != "" || strings.TrimSpace(dedupeFrom) != "" || strings.TrimSpace(dedupeTo) != "") {
			fromTime, toTime, label, err := period.ParseRange(period.Options{
				Date: dedupeDate,
				From: dedupeFrom,
				To:   dedupeTo,
			})
			if err != nil {
				return err
			}
			if !fromTime.IsZero() {
				fromPtr = &fromTime
			}
			if !toTime.IsZero() {
				toPtr = &toTime
			}
			periodLabel = label
		}

		var svc *service.DedupeService
		targetLabel := "local SQLite"
		if dedupeRemote {
			targetLabel = "Turso Cloud"
			svc, err = app.RemoteDedupeService()
		} else {
			svc, err = app.DedupeService()
		}
		if err != nil {
			return err
		}

		res, err := svc.Run(cmd.Context(), model.DedupeOptions{
			Window: window,
			Apply:  dedupeApply,
			Artist: dedupeArtist,
			Title:  dedupeTitle,
			From:   fromPtr,
			To:     toPtr,
			IDs:    dedupeIDs,
		})
		if err != nil {
			return err
		}

		modeLabel := "DRY-RUN (no changes written)"
		if res.Applied {
			modeLabel = "APPLIED"
		}

		if hasIDs {
			return printDedupeIDResult(modeLabel, targetLabel, dedupeIDs, res)
		}

		fmt.Println(ui.Header(fmt.Sprintf("Scrobble Deduplication (%s | %s)", modeLabel, targetLabel)))

		rows := []ui.KV{
			{Label: "Window Tolerance", Value: res.Window.String()},
			{Label: "Scanned Rows", Value: formatNumber(res.TotalScanned)},
			{Label: "Duplicate Groups", Value: formatNumber(len(res.Clusters))},
			{Label: "Duplicate Rows", Value: formatNumber(res.DuplicateCount), Highlight: res.DuplicateCount > 0},
		}
		if periodLabel != "" {
			rows = append(rows, ui.KV{Label: "Period", Value: periodLabel})
		}
		if strings.TrimSpace(dedupeArtist) != "" {
			rows = append(rows, ui.KV{Label: "Artist Filter", Value: dedupeArtist})
		}
		if strings.TrimSpace(dedupeTitle) != "" {
			rows = append(rows, ui.KV{Label: "Title Filter", Value: dedupeTitle})
		}
		if res.Applied {
			rows = append(rows, ui.KV{Label: "Deleted Rows", Value: formatNumber(res.DeletedCount), Highlight: res.DeletedCount > 0})
		}
		fmt.Println(ui.KeyValues(rows))

		if len(res.Clusters) == 0 {
			fmt.Println()
			fmt.Println(ui.Empty("No duplicate scrobbles found."))
			return nil
		}

		displayCount := len(res.Clusters)
		if dedupeLimit > 0 && displayCount > dedupeLimit {
			displayCount = dedupeLimit
		}

		fmt.Println()
		fmt.Println(ui.SectionHeading(fmt.Sprintf("Showing %d of %d duplicate groups", displayCount, len(res.Clusters))))
		for i := range displayCount {
			c := res.Clusters[i]
			keptTime := time.Unix(c.Kept.PlayedAt, 0).Local().Format("2006-01-02 15:04:05")
			fmt.Printf("%s %s %s %s\n",
				ui.Muted.Render(fmt.Sprintf("[%d]", i+1)),
				ui.Value.Render(c.Artist),
				ui.Muted.Render("—"),
				ui.Highlight.Render(c.CanonicalTitle),
			)
			fmt.Printf("    %s %s %s raw=%q %s\n",
				ui.Success.Render("KEEP  :"),
				ui.Value.Render(keptTime),
				ui.Muted.Render("|"),
				c.Kept.RawTitle,
				ui.Muted.Render(fmt.Sprintf("(id: %s)", shortID(c.Kept.ID))),
			)
			for _, dup := range c.Duplicates {
				dupTime := time.Unix(dup.PlayedAt, 0).Local().Format("2006-01-02 15:04:05")
				delta := dup.PlayedAt - c.Kept.PlayedAt
				fmt.Printf("    %s %s %s %s raw=%q %s\n",
					ui.Error.Render("REMOVE:"),
					ui.Value.Render(dupTime),
					ui.Warning.Render(fmt.Sprintf("(%+ds)", delta)),
					ui.Muted.Render("|"),
					dup.RawTitle,
					ui.Muted.Render(fmt.Sprintf("(id: %s)", shortID(dup.ID))),
				)
			}
		}

		if !res.Applied {
			fmt.Println()
			fmt.Println(ui.Tip(fmt.Sprintf("Run the same command with --apply to delete %s duplicate rows.",
				formatNumber(res.DuplicateCount))))
		}

		return nil
	},
}

func printDedupeIDResult(modeLabel, targetLabel string, rawIDs []string, res *model.DedupeResult) error {
	fmt.Println(ui.Header(fmt.Sprintf("Scrobble Targeted Deletion by ID (%s | %s)", modeLabel, targetLabel)))

	rows := []ui.KV{
		{Label: "ID Prefixes", Value: strings.Join(rawIDs, ", ")},
		{Label: "Matched Rows", Value: formatNumber(len(res.MatchedRecords)), Highlight: len(res.MatchedRecords) > 0},
	}
	if res.Applied {
		rows = append(rows, ui.KV{Label: "Deleted Rows", Value: formatNumber(res.DeletedCount), Highlight: res.DeletedCount > 0})
	}
	fmt.Println(ui.KeyValues(rows))

	if len(res.MatchedRecords) == 0 {
		fmt.Println()
		fmt.Println(ui.Empty("No scrobble rows matched the provided ID prefixes."))
		return nil
	}

	fmt.Println()
	fmt.Println(ui.SectionHeading(fmt.Sprintf("Matched %d row(s)", len(res.MatchedRecords))))
	for _, rec := range res.MatchedRecords {
		playedTime := time.Unix(rec.PlayedAt, 0).Local().Format("2006-01-02 15:04:05")
		fmt.Printf("    %s %s %s %s — %s %s\n",
			ui.Error.Render("MATCH :"),
			ui.Value.Render(playedTime),
			ui.Muted.Render("|"),
			ui.Value.Render(rec.RawArtist),
			ui.Highlight.Render(rec.RawTitle),
			ui.Muted.Render(fmt.Sprintf("(id: %s)", shortID(rec.ID))),
		)
	}

	if !res.Applied {
		fmt.Println()
		fmt.Println(ui.Tip(fmt.Sprintf("Run `scrobbles dedupe --ids %s --apply` to delete %s matched row(s).",
			strings.Join(rawIDs, ","), formatNumber(len(res.MatchedRecords)))))
	}

	return nil
}

func shortID(id string) string {
	if len(id) <= 8 {
		return id
	}
	return id[:8]
}

func init() {
	dedupeCmd.Flags().StringVar(&dedupeWindowStr, "window", service.DefaultDedupeWindow.String(), "Max time difference between plays to treat as duplicate (e.g., 0s, 15s, 30s)")
	dedupeCmd.Flags().BoolVar(&dedupeApply, "apply", false, "Delete detected duplicate or matched rows (default is dry-run)")
	dedupeCmd.Flags().BoolVar(&dedupeRemote, "remote", false, "Run deduplication directly against Turso Cloud instead of local SQLite")
	dedupeCmd.Flags().IntVarP(&dedupeLimit, "limit", "n", 25, "Max duplicate groups to preview in output (0 for all)")
	dedupeCmd.Flags().StringVarP(&dedupeArtist, "artist", "a", "", "Filter scan to a specific artist (alias-aware, case-insensitive)")
	dedupeCmd.Flags().StringVar(&dedupeTitle, "title", "", "Filter scan to a specific track title (alias-aware, case-insensitive)")
	dedupeCmd.Flags().StringSliceVar(&dedupeIDs, "ids", nil, "Directly target/delete rows by ID or prefix (comma-separated, min 6 chars)")
	dedupeCmd.Flags().StringVar(&dedupeDate, "date", "", "Filter scan to a specific date or anchor (YYYY, YYYY-MM, YYYY-MM-DD, today, etc.)")
	dedupeCmd.Flags().StringVar(&dedupeFrom, "from", "", "Filter scan starting from this date/timestamp")
	dedupeCmd.Flags().StringVar(&dedupeTo, "to", "", "Filter scan up to this date/timestamp")
	rootCmd.AddCommand(dedupeCmd)
}
