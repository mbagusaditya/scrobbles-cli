package cmd

import (
	"fmt"

	"github.com/mbagusaditya/scrobbles-cli/internal/repository"
	"github.com/mbagusaditya/scrobbles-cli/internal/ui"
	"github.com/spf13/cobra"
)

var (
	aliasImportFile string
	aliasExportFile string
)

var aliasImportCmd = &cobra.Command{
	Use:   "import",
	Short: "Import alias rules from a JSON file into SQLite",
	Example: `  scrobbles alias import
  scrobbles alias import --file ./aliases.backup.json`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		aliasSvc, err := app.AliasService()
		if err != nil {
			return humanizeError(err)
		}

		jsonRepo, err := repository.NewJSONAliasRepository(aliasImportFile)
		if err != nil {
			return humanizeError(err)
		}

		res, err := aliasSvc.ImportFromJSON(cmd.Context(), jsonRepo)
		if err != nil {
			return humanizeError(err)
		}

		fmt.Println(ui.Success.Render("Aliases imported successfully!"))
		fmt.Println(ui.KeyValues([]ui.KV{
			{Label: "Source", Value: jsonRepo.Location()},
			{Label: "Artists", Value: fmt.Sprintf("%d inserted, %d skipped", res.ArtistsInserted, res.ArtistsSkipped)},
			{Label: "Tracks", Value: fmt.Sprintf("%d inserted, %d skipped", res.TracksInserted, res.TracksSkipped)},
		}))
		return nil
	},
}

var aliasExportCmd = &cobra.Command{
	Use:   "export",
	Short: "Export alias rules from SQLite to a JSON file",
	Example: `  scrobbles alias export
  scrobbles alias export --file ./aliases.backup.json`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		aliasSvc, err := app.AliasService()
		if err != nil {
			return humanizeError(err)
		}

		jsonRepo, err := repository.NewJSONAliasRepository(aliasExportFile)
		if err != nil {
			return humanizeError(err)
		}

		if err := aliasSvc.ExportToJSON(cmd.Context(), jsonRepo); err != nil {
			return humanizeError(err)
		}

		fmt.Println(ui.Success.Render("Aliases exported successfully!"))
		fmt.Println(ui.KeyValues([]ui.KV{
			{Label: "Destination", Value: jsonRepo.Location()},
			{Label: "Artists", Value: fmt.Sprintf("%d rule(s)", len(aliasSvc.ListArtistAliases()))},
			{Label: "Tracks", Value: fmt.Sprintf("%d rule(s)", len(aliasSvc.ListTrackAliases()))},
		}))
		return nil
	},
}
