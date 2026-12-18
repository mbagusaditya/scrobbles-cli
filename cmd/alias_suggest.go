package cmd

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/ui"
	"github.com/spf13/cobra"
)

var (
	aliasSuggestType          string
	aliasSuggestArtist        string
	aliasSuggestMinPlays      int
	aliasSuggestMinConfidence float64
	aliasSuggestApply         bool
)

var aliasSuggestCmd = &cobra.Command{
	Use:   "suggest",
	Short: "Detect candidate duplicate artist and track names from local SQLite",
	Example: `  scrobbles alias suggest
  scrobbles alias suggest --type track -a "MyGO!!!!!"
  scrobbles alias suggest --min-confidence 0.70 --min-plays 2 --apply`,
	Args: cobra.NoArgs,
	RunE: runAliasSuggest,
}

func runAliasSuggest(cmd *cobra.Command, args []string) error {
	suggestSvc, err := app.AliasSuggestService()
	if err != nil {
		return humanizeError(err)
	}

	limit := aliasListLimit
	if limit == 0 {
		limit = 20
	}

	suggestions, err := suggestSvc.Suggest(cmd.Context(), model.AliasSuggestOptions{
		Type:          aliasSuggestType,
		Artist:        aliasSuggestArtist,
		MinPlays:      aliasSuggestMinPlays,
		MinConfidence: aliasSuggestMinConfidence,
		Limit:         limit,
	})
	if err != nil {
		return humanizeError(err)
	}

	if len(suggestions) == 0 {
		fmt.Println(ui.Empty("No alias suggestions found matching the current filters."))
		return nil
	}

	fmt.Println(ui.Header(fmt.Sprintf("Alias Suggestions (%d found)", len(suggestions))))

	numWidth := len(strconv.Itoa(len(suggestions)))
	for i, s := range suggestions {
		confPct := int(s.Confidence*100 + 0.5)
		tag := ui.BadgeTag(s.Artist)
		if s.Kind == "artist" {
			tag = ui.BadgeTag("artist")
		}

		confStyled := ui.Warning.Render(fmt.Sprintf("%d%%", confPct))
		if confPct >= 90 {
			confStyled = ui.Highlight.Render(fmt.Sprintf("%d%%", confPct))
		}

		fmt.Printf("  %s %s %s %s  %s  %s %s\n",
			ui.Muted.Render(fmt.Sprintf("%*d.", numWidth, i+1)),
			tag,
			ui.Value.Render(fmt.Sprintf("%q", s.From)),
			ui.Muted.Render(fmt.Sprintf("(%s plays)", formatNumber(s.FromPlays))),
			ui.Muted.Render("->"),
			ui.Highlight.Render(fmt.Sprintf("%q", s.To)),
			ui.Muted.Render(fmt.Sprintf("(%s plays)", formatNumber(s.ToPlays))),
		)
		fmt.Printf("     %s %s  %s  %s %s\n\n",
			ui.Label.Render("Reason:"),
			ui.Value.Render(s.Reason),
			ui.Muted.Render("|"),
			ui.Label.Render("Confidence:"),
			confStyled,
		)
	}

	if !aliasSuggestApply {
		fmt.Println(ui.Tip("Re-run with --apply to interactively save selected suggestions."))
		return nil
	}

	aliasSvc, err := app.AliasService()
	if err != nil {
		return humanizeError(err)
	}

	reader := bufio.NewReader(os.Stdin)
	saved := 0
	for i, s := range suggestions {
		var prompt string
		if s.Kind == "artist" {
			prompt = fmt.Sprintf("[%d/%d] Save artist alias %q -> %q? [y/N]: ", i+1, len(suggestions), s.From, s.To)
		} else {
			prompt = fmt.Sprintf("[%d/%d] Save track alias [%s] %q -> %q? [y/N]: ", i+1, len(suggestions), s.Artist, s.From, s.To)
		}
		fmt.Print(prompt)

		line, err := reader.ReadString('\n')
		if err != nil {
			break
		}
		ans := strings.ToLower(strings.TrimSpace(line))
		if ans != "y" && ans != "yes" {
			continue
		}

		if s.Kind == "artist" {
			err = aliasSvc.AddArtistAlias(s.From, s.To)
		} else {
			err = aliasSvc.AddTrackAlias(s.Artist, s.From, s.To)
		}
		if err != nil {
			fmt.Println("  " + ui.Warning.Render(fmt.Sprintf("Skipped (error): %v", err)))
			continue
		}
		saved++
		fmt.Println("  " + ui.Success.Render("Saved."))
	}

	fmt.Println()
	fmt.Println(ui.StatusLine("Applied", fmt.Sprintf("%d of %d suggestion(s)", saved, len(suggestions)), ui.StatusSuccess))
	return nil
}
