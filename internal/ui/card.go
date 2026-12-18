package ui

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

var ansiEscapeRe = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

// StripANSI removes terminal ANSI escape sequences so copied clipboard text stays clean.
func StripANSI(s string) string {
	return ansiEscapeRe.ReplaceAllString(s, "")
}

// StatTile renders a compact KPI tile with a highlighted value above a muted label.
func StatTile(label, value string, minWidth int) string {
	val := Highlight.Render(value)
	lbl := Muted.Render(label)
	content := lipgloss.JoinVertical(lipgloss.Left, val, lbl)

	style := lipgloss.NewStyle().Padding(0, 2, 0, 0)
	if minWidth > 0 {
		style = style.Width(minWidth)
	}
	return style.Render(content)
}

// HeroCard renders a rounded-border accent banner with a title, subtitle, and horizontal KPI tiles.
func HeroCard(title, subtitle string, tiles []string) string {
	header := Title.Render(title)
	if subtitle != "" {
		header += "  " + Muted.Render("· "+subtitle)
	}

	parts := []string{header}
	if len(tiles) > 0 {
		parts = append(parts, "", lipgloss.JoinHorizontal(lipgloss.Top, tiles...))
	}

	body := lipgloss.JoinVertical(lipgloss.Left, parts...)
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorAccent).
		Padding(1, 2).
		Render(body)
}

// Card renders a rounded-border box with a bold section title and inner content.
func Card(title, body string, width int) string {
	content := body
	if title != "" {
		content = lipgloss.JoinVertical(lipgloss.Left, Section.Render(title), "", body)
	}

	style := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorBorder).
		Padding(0, 2)
	if width > 0 {
		style = style.Width(width)
	}
	return style.Render(content)
}

// HorizontalPair places two rendered blocks side-by-side with a compact gap.
func HorizontalPair(left, right string) string {
	return lipgloss.JoinHorizontal(lipgloss.Top, left, "  ", right)
}

// MiniBar renders a compact block bar where peak items use the accent color.
func MiniBar(value, maxVal, width int, peak bool) string {
	if width <= 0 {
		return ""
	}
	filled := 0
	if maxVal > 0 && value > 0 {
		filled = (value * width) / maxVal
		if filled == 0 {
			filled = 1
		}
	}
	if filled > width {
		filled = width
	}

	barText := strings.Repeat("█", filled)
	emptyText := strings.Repeat("░", width-filled)
	if peak {
		return Highlight.Render(barText) + Border.Render(emptyText)
	}
	return Muted.Render(barText) + Border.Render(emptyText)
}
