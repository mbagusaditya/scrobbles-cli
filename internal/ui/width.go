package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
)

// VisualWidth returns the rendered terminal column width of s,
// ignoring ANSI escape sequences and accounting for wide CJK runes.
func VisualWidth(s string) int {
	return lipgloss.Width(s)
}

// PadRight appends ASCII spaces to s until its visual width reaches targetWidth.
// Safe for both ANSI-styled strings and wide CJK characters.
func PadRight(s string, targetWidth int) string {
	if w := VisualWidth(s); w < targetWidth {
		return s + strings.Repeat(" ", targetWidth-w)
	}
	return s
}

// PadLeft prepends ASCII spaces to s until its visual width reaches targetWidth.
// Safe for both ANSI-styled strings and wide CJK characters.
func PadLeft(s string, targetWidth int) string {
	if w := VisualWidth(s); w < targetWidth {
		return strings.Repeat(" ", targetWidth-w) + s
	}
	return s
}

// Truncate trims a plain (unstyled) string so its visual width does not exceed maxWidth,
// appending an ellipsis ("…") when truncated. Always call Truncate before applying ANSI styles.
func Truncate(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return s
	}
	if runewidth.StringWidth(s) <= maxWidth {
		return s
	}
	return runewidth.Truncate(s, maxWidth, "…")
}

// MaxVisualWidth computes the maximum visual width across items using textFn.
func MaxVisualWidth(count int, textFn func(i int) string) int {
	maxW := 0
	for i := range count {
		if w := VisualWidth(textFn(i)); w > maxW {
			maxW = w
		}
	}
	return maxW
}
