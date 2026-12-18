package ui

import "github.com/charmbracelet/lipgloss"

// Semantic color palette that adapts cleanly to light and dark terminals.
// lipgloss automatically disables ANSI codes when stdout is piped or NO_COLOR is set.
var (
	colorAccent  = lipgloss.AdaptiveColor{Light: "#2B6F91", Dark: "#77BBDD"}
	colorText    = lipgloss.AdaptiveColor{Light: "#1F2937", Dark: "#E5E7EB"}
	colorMuted   = lipgloss.AdaptiveColor{Light: "#6B7280", Dark: "#9CA3AF"}
	colorBorder  = lipgloss.AdaptiveColor{Light: "#D1D5DB", Dark: "#4B5563"}
	colorSuccess = lipgloss.AdaptiveColor{Light: "#15803D", Dark: "#4ADE80"}
	colorWarning = lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#FBBF24"}
	colorError   = lipgloss.AdaptiveColor{Light: "#B91C1C", Dark: "#F87171"}
	colorBadgeBg = lipgloss.AdaptiveColor{Light: "#E1F0F7", Dark: "#1B3442"}
)

var (
	// Title styles top-level command banners.
	Title = lipgloss.NewStyle().
		Bold(true).
		Foreground(colorAccent)

	// Section styles sub-section headings inside a command output.
	Section = lipgloss.NewStyle().
		Bold(true).
		Foreground(colorText)

	// Label styles left-hand keys in key-value blocks.
	Label = lipgloss.NewStyle().
		Foreground(colorMuted)

	// Value styles primary values and plain content.
	Value = lipgloss.NewStyle().
		Foreground(colorText)

	// Highlight emphasizes key numbers such as playcounts or high confidence scores.
	Highlight = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorAccent)

	// Muted styles hints, separators, secondary paths, and empty states.
	Muted = lipgloss.NewStyle().
		Foreground(colorMuted)

	// Border styles subtle horizontal rules and table dividers.
	Border = lipgloss.NewStyle().
		Foreground(colorBorder)

	// Success styles positive outcomes (saved, synced, completed).
	Success = lipgloss.NewStyle().
		Foreground(colorSuccess)

	// Warning styles non-fatal notices (skipped, unlinked, unresolved tips).
	Warning = lipgloss.NewStyle().
		Foreground(colorWarning)

	// Error styles failure indicators.
	Error = lipgloss.NewStyle().
		Bold(true).
		Foreground(colorError)

	// Badge styles compact entity or status tags (e.g., artist/kind labels).
	Badge = lipgloss.NewStyle().
		Foreground(colorAccent).
		Background(colorBadgeBg).
		Padding(0, 1)
)
