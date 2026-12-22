package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"

	"github.com/mbagusaditya/scrobbles-cli/internal/ui"
)

var ansiEscapeRe = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

func stripANSI(s string) string {
	return ansiEscapeRe.ReplaceAllString(s, "")
}

func copyOutput(text, label string, strip bool) error {
	if strip {
		text = stripANSI(text)
	}
	if err := copyToClipboard(text); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, ui.Success.Render(fmt.Sprintf("✓ Copied %s to clipboard.", label)))
	return nil
}

// normalizeLimit clamps limit within [1, maxLimit], falling back to defaultLimit if <= 0.
func normalizeLimit(limit, defaultLimit, maxLimit int) int {
	if limit > maxLimit {
		fmt.Fprintf(os.Stderr, "⚠️  Limit exceeds maximum, automatically clamped to %d.\n", maxLimit)
		return maxLimit
	}
	if limit <= 0 {
		return defaultLimit
	}
	return limit
}

// normalizePagination clamps limit and page within valid bounds.
func normalizePagination(limit, page, defaultLimit, maxLimit int) (int, int) {
	limit = normalizeLimit(limit, defaultLimit, maxLimit)
	if page <= 0 {
		page = 1
	}
	return limit, page
}

// copyToClipboard copies text to the system clipboard using native OS/WSL utilities
// without requiring CGO or X11 build dependencies.
func copyToClipboard(text string) error {
	candidates := [][]string{
		{"powershell.exe", "-NoProfile", "-Command", "[Console]::InputEncoding = [System.Text.Encoding]::UTF8; Set-Clipboard -Value ([Console]::In.ReadToEnd())"}, // WSL 2 & Windows
		{"pbcopy"},                           // macOS
		{"wl-copy"},                          // Wayland
		{"xclip", "-selection", "clipboard"}, // X11 (xclip)
		{"xsel", "--clipboard", "--input"},   // X11 (xsel)
	}

	for _, args := range candidates {
		binPath, err := exec.LookPath(args[0])
		if err != nil {
			continue
		}

		cmd := exec.Command(binPath, args[1:]...)
		cmd.Stdin = strings.NewReader(text)
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("clipboard command %q failed: %w", args[0], err)
		}
		return nil
	}

	return fmt.Errorf("no clipboard utility found (tried powershell.exe, pbcopy, wl-copy, xclip, xsel)")
}
