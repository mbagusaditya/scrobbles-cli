package cmd

import (
	"fmt"
	"runtime"

	"github.com/spf13/cobra"

	"github.com/mbagusaditya/scrobbles-cli/internal/ui"
)

// These variables can be overridden at build time using:
// go build -ldflags="-X 'github.com/mbagusaditya/scrobbles-cli/cmd.Version=v1.0.0' ..."
var (
	Version   = "v3.3.0-dev"
	GitCommit = "none"
	BuildDate = "unknown"
)

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Display application version information",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println(ui.Title.Render("scrobbles-cli") + " " + ui.Highlight.Render(Version))
		fmt.Println(ui.KeyValues([]ui.KV{
			{Label: "Commit", Value: GitCommit},
			{Label: "Build Date", Value: BuildDate},
			{Label: "Go Version", Value: fmt.Sprintf("%s (%s/%s)", runtime.Version(), runtime.GOOS, runtime.GOARCH)},
		}))
	},
}

func init() {
	rootCmd.AddCommand(versionCmd)
}
