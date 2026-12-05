package cmd

import (
	"errors"
	"fmt"
	"net"
	"strings"

	"github.com/mbagusaditya/scrobbles-cli/internal/provider"
)

// humanizeError translates low-level driver, network, and provider errors into actionable messages.
func humanizeError(err error) error {
	if err == nil {
		return nil
	}

	if errors.Is(err, provider.ErrProRequired) {
		return fmt.Errorf("Last.fm blocked access to recent tracks (requires Last.fm Pro).\n-> Switch to a free provider with: scrobbles config source=LISTENBRAINZ (or source=TEALFM)")
	}

	if errors.Is(err, provider.ErrInvalidConfig) {
		return fmt.Errorf("provider configuration is incomplete: %w\n-> Run 'scrobbles config' to inspect or update your settings", err)
	}

	errMsg := err.Error()

	// 1. DNS / Host resolution errors
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) || strings.Contains(errMsg, "no such host") {
		return fmt.Errorf("failed to connect to host: DNS lookup failed.\n-> Check your internet connection or DATABASE_URL in ~/.config/scrobbles/config.env")
	}

	// 2. Network connection / Timeout errors
	if strings.Contains(errMsg, "connection refused") || strings.Contains(errMsg, "i/o timeout") {
		return fmt.Errorf("failed to connect to server: connection refused or timed out.\n-> Ensure your internet connection is active and the target endpoint is reachable")
	}

	// 3. Database authentication errors
	if strings.Contains(errMsg, "401") || strings.Contains(errMsg, "unauthorized") || strings.Contains(errMsg, "authentication failed") {
		return fmt.Errorf("database authentication failed: invalid access token.\n-> Check DATABASE_AUTH_TOKEN in your configuration")
	}

	// 4. External API forbidden / invalid key errors
	if strings.Contains(errMsg, "403") || strings.Contains(errMsg, "Forbidden") {
		return fmt.Errorf("access denied by external service (HTTP 403).\n-> Verify your API key or access token using 'scrobbles config'")
	}

	return err
}
