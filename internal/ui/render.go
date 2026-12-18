package ui

import (
	"fmt"
	"strings"
)

// StatusKind determines the semantic style used by StatusLine.
type StatusKind int

const (
	StatusNeutral StatusKind = iota
	StatusSuccess
	StatusWarning
	StatusError
)

// KV represents a single label-value pair for aligned key-value blocks.
type KV struct {
	Label     string
	Value     string
	Highlight bool
}

// Header renders a consistent top-level command banner.
func Header(title string) string {
	return Title.Render(fmt.Sprintf("=== %s ===", title)) + "\n"
}

// SectionHeading renders a compact section header with a subtle underline rule.
func SectionHeading(title string) string {
	return Section.Render(title) + "\n" + Border.Render(strings.Repeat("─", VisualWidth(title)))
}

// KeyValues renders aligned "Label : Value" rows using visual column widths.
func KeyValues(rows []KV) string {
	if len(rows) == 0 {
		return ""
	}

	maxLabel := MaxVisualWidth(len(rows), func(i int) string {
		return rows[i].Label
	})

	var b strings.Builder
	for i, row := range rows {
		label := Label.Render(PadRight(row.Label, maxLabel))
		sep := Muted.Render(" : ")

		val := Value.Render(row.Value)
		if row.Highlight {
			val = Highlight.Render(row.Value)
		}

		b.WriteString(label)
		b.WriteString(sep)
		b.WriteString(val)
		if i < len(rows)-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// Tip renders a subtle footnote hint for follow-up actions.
func Tip(msg string) string {
	return Warning.Render("Tip: ") + Muted.Render(msg)
}

// Empty renders a muted empty-state message.
func Empty(msg string) string {
	return Muted.Render(msg)
}

// StatusLine renders a label-value line colored by status severity.
func StatusLine(label, value string, kind StatusKind) string {
	styledVal := Value.Render(value)
	switch kind {
	case StatusSuccess:
		styledVal = Success.Render(value)
	case StatusWarning:
		styledVal = Warning.Render(value)
	case StatusError:
		styledVal = Error.Render(value)
	}
	return Label.Render(label) + Muted.Render(": ") + styledVal
}

// BadgeTag renders a compact bracketed label tag.
func BadgeTag(text string) string {
	return Badge.Render(text)
}
