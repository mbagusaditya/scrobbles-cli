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
  scrobbles config rocksky.identifier=alice.bsky.social
  scrobbles config db.path=/path/to/scrobbles.db
  scrobbles config db.path=
  scrobbles config turso.url=libsql://your-db.turso.io turso.auth_token=your_token`,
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
		printActiveConfig(cfg.ConfigFilePath, cfg.LocalDBPath, cfg.LocalDBSource, cfg.Source,
			cfg.ListenBrainz.Username, cfg.ListenBrainz.Token,
			cfg.TealFM.Identifier, cfg.TealFM.PDSURL,
			cfg.Rocksky.Identifier, cfg.Rocksky.PDSURL,
			cfg.LastFM.Username, cfg.LastFM.APIKey,
			cfg.DatabaseURL, cfg.DatabaseAuthToken)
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
		normKey := strings.ToLower(key)
		if normKey == "db.path" || normKey == "local_db_path" {
			if val == "" {
				displayVal = fmt.Sprintf("(unset → %s)", cfg.LocalDBPath)
			} else {
				displayVal = cfg.LocalDBPath
			}
		} else if strings.Contains(normKey, "token") || strings.Contains(normKey, "key") || strings.Contains(normKey, "secret") {
			displayVal = maskSecret(val)
		}
		fmt.Println(ui.StatusLine("Updated "+normKey, displayVal, ui.StatusSuccess))

		if strings.EqualFold(key, "source") && strings.EqualFold(val, provider.SourceLastFM) {
			fmt.Println(ui.Tip("Last.fm user.getRecentTracks requires an active Last.fm Pro subscription (API error 33 otherwise)."))
		}
	}

	return nil
}

func printActiveConfig(path, localDBPath, localDBSource, source, lbUser, lbToken, tealID, tealPDS, rockID, rockPDS, lfmUser, lfmKey, tursoURL, tursoToken string) {
	sourceVal := source
	if source == provider.SourceLastFM {
		sourceVal += " (Pro Only for recent tracks)"
	}

	localDBVal := localDBPath
	if localDBSource != "" {
		localDBVal = fmt.Sprintf("%s (%s)", localDBPath, localDBSource)
	}

	fmt.Println(ui.Header("Provider Configuration"))
	fmt.Println(ui.KeyValues([]ui.KV{
		{Label: "Config File", Value: path},
		{Label: "Local DB", Value: localDBVal},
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

	fmt.Println()
	fmt.Println(ui.SectionHeading("Turso Cloud"))
	fmt.Println(ui.KeyValues([]ui.KV{
		{Label: "turso.url", Value: valueOrUnset(tursoURL)},
		{Label: "turso.auth_token", Value: maskSecret(tursoToken)},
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
