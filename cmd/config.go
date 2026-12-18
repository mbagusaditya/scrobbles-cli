package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mbagusaditya/scrobbles-cli/internal/provider"
	"github.com/mbagusaditya/scrobbles-cli/internal/ui"
)

var configCmd = &cobra.Command{
	Use:   "config [key=value ...]",
	Short: "View or update scrobbles-cli provider configuration",
	Long: `View active scrobble provider settings or update configuration values stored in ~/.config/scrobbles/config.json.

Examples:
  scrobbles config
  scrobbles config source=LISTENBRAINZ
  scrobbles config source=TEALFM
  scrobbles config source=ROCKSKY
  scrobbles config source=LASTFM
  scrobbles config listenbrainz.username=alice
  scrobbles config tealfm.identifier=alice.bsky.social
  scrobbles config rocksky.identifier=alice.bsky.social`,
	RunE: runConfig,
}

func init() {
	rootCmd.AddCommand(configCmd)
}

func runConfig(cmd *cobra.Command, args []string) error {
	cfg, err := app.Config()
	if err != nil {
		return humanizeError(err)
	}

	if len(args) == 0 {
		printActiveConfig(cfg.ConfigFilePath, cfg.Source,
			cfg.ListenBrainz.Username, cfg.ListenBrainz.Token,
			cfg.TealFM.Identifier, cfg.TealFM.PDSURL,
			cfg.Rocksky.Identifier, cfg.Rocksky.PDSURL,
			cfg.LastFM.Username, cfg.LastFM.APIKey)
		return nil
	}

	for _, arg := range args {
		parts := strings.SplitN(arg, "=", 2)
		if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" {
			return fmt.Errorf("invalid argument %q: expected key=value format", arg)
		}

		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])

		if err := cfg.Set(key, val); err != nil {
			return err
		}

		displayVal := val
		if strings.Contains(strings.ToLower(key), "token") || strings.Contains(strings.ToLower(key), "key") || strings.Contains(strings.ToLower(key), "secret") {
			displayVal = maskSecret(val)
		}
		fmt.Println(ui.StatusLine("Updated "+strings.ToLower(key), displayVal, ui.StatusSuccess))

		if strings.EqualFold(key, "source") && strings.EqualFold(val, provider.SourceLastFM) {
			fmt.Println(ui.Tip("Last.fm user.getRecentTracks requires an active Last.fm Pro subscription (API error 33 otherwise)."))
		}
	}

	return nil
}

func printActiveConfig(path, source, lbUser, lbToken, tealID, tealPDS, rockID, rockPDS, lfmUser, lfmKey string) {
	sourceVal := source
	if source == provider.SourceLastFM {
		sourceVal += " (Pro Only for recent tracks)"
	}

	fmt.Println(ui.Header("Provider Configuration"))
	fmt.Println(ui.KeyValues([]ui.KV{
		{Label: "Config File", Value: path},
		{Label: "Active Source", Value: sourceVal, Highlight: true},
	}))

	fmt.Println()
	fmt.Println(ui.SectionHeading("ListenBrainz"))
	fmt.Println(ui.KeyValues([]ui.KV{
		{Label: "listenbrainz.username", Value: valueOrUnset(lbUser)},
		{Label: "listenbrainz.token", Value: maskSecret(lbToken)},
	}))

	fmt.Println()
	fmt.Println(ui.SectionHeading("teal.fm"))
	fmt.Println(ui.KeyValues([]ui.KV{
		{Label: "tealfm.identifier", Value: valueOrUnset(tealID)},
		{Label: "tealfm.pds_url", Value: valueOrDefault(tealPDS, "(auto-discover)")},
	}))

	fmt.Println()
	fmt.Println(ui.SectionHeading("Rocksky"))
	fmt.Println(ui.KeyValues([]ui.KV{
		{Label: "rocksky.identifier", Value: valueOrUnset(rockID)},
		{Label: "rocksky.pds_url", Value: valueOrDefault(rockPDS, "(auto-discover)")},
	}))

	fmt.Println()
	fmt.Println(ui.SectionHeading("Last.fm"))
	fmt.Println(ui.KeyValues([]ui.KV{
		{Label: "lastfm.username", Value: valueOrUnset(lfmUser)},
		{Label: "lastfm.api_key", Value: maskSecret(lfmKey)},
	}))
}

func valueOrUnset(v string) string {
	if strings.TrimSpace(v) == "" {
		return "(not set)"
	}
	return v
}

func valueOrDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

func maskSecret(secret string) string {
	s := strings.TrimSpace(secret)
	if s == "" {
		return "(not set)"
	}
	if len(s) <= 8 {
		return "********"
	}
	return s[:4] + strings.Repeat("*", len(s)-8) + s[len(s)-4:]
}
