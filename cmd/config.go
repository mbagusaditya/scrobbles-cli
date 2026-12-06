package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mbagusaditya/scrobbles-cli/internal/provider"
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
		fmt.Printf("Updated %s = %s\n", strings.ToLower(key), displayVal)

		if strings.EqualFold(key, "source") && strings.EqualFold(val, provider.SourceLastFM) {
			fmt.Println("Note: Last.fm user.getRecentTracks requires an active Last.fm Pro subscription (API error 33 otherwise).")
		}
	}

	return nil
}

func printActiveConfig(path, source, lbUser, lbToken, tealID, tealPDS, rockID, rockPDS, lfmUser, lfmKey string) {
	fmt.Printf("Config File : %s\n", path)
	fmt.Printf("Source      : %s", source)
	if source == provider.SourceLastFM {
		fmt.Print(" (Pro Only for recent tracks)")
	}
	fmt.Println("\n")

	fmt.Println("[ListenBrainz]")
	fmt.Printf("  listenbrainz.username : %s\n", valueOrUnset(lbUser))
	fmt.Printf("  listenbrainz.token    : %s\n\n", maskSecret(lbToken))

	fmt.Println("[teal.fm]")
	fmt.Printf("  tealfm.identifier     : %s\n", valueOrUnset(tealID))
	fmt.Printf("  tealfm.pds_url        : %s\n\n", valueOrDefault(tealPDS, "(auto-discover)"))

	fmt.Println("[Rocksky]")
	fmt.Printf("  rocksky.identifier    : %s\n", valueOrUnset(rockID))
	fmt.Printf("  rocksky.pds_url       : %s\n\n", valueOrDefault(rockPDS, "(auto-discover)"))

	fmt.Println("[Last.fm]")
	fmt.Printf("  lastfm.username       : %s\n", valueOrUnset(lfmUser))
	fmt.Printf("  lastfm.api_key        : %s\n", maskSecret(lfmKey))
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
