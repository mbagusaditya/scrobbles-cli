package ui

import "strings"

// Align controls horizontal alignment for a table column.
type Align int

const (
	AlignLeft Align = iota
	AlignRight
)

// Column defines a table column header, alignment, and optional max visual width.
type Column struct {
	Header string
	Align  Align
	MaxW   int // 0 = auto-size to widest cell
}

// Table is a lightweight CJK-safe table builder with subtle separators and clean copy-paste output.
type Table struct {
	columns []Column
	rows    [][]string
	gap     string
}

// NewTable creates a new Table with the provided column definitions.
func NewTable(columns ...Column) *Table {
	return &Table{
		columns: columns,
		gap:     "  ",
	}
}

// AddRow appends a row of plain (unstyled) string values.
func (t *Table) AddRow(cells ...string) {
	row := make([]string, len(t.columns))
	copy(row, cells)
	t.rows = append(t.rows, row)
}

// String renders the table with CJK-accurate column widths, optional truncation,
// a subtle header divider, and ANSI-styled headers.
func (t *Table) String() string {
	if len(t.columns) == 0 {
		return ""
	}

	widths := t.computeWidths()

	var b strings.Builder

	// Header row
	for i, col := range t.columns {
		if i > 0 {
			b.WriteString(t.gap)
		}
		header := Truncate(col.Header, col.MaxW)
		if col.Align == AlignRight {
			header = PadLeft(header, widths[i])
		} else {
			header = PadRight(header, widths[i])
		}
		b.WriteString(Section.Render(header))
	}
	b.WriteByte('\n')

	// Divider row
	for i, w := range widths {
		if i > 0 {
			b.WriteString(t.gap)
		}
		b.WriteString(Border.Render(strings.Repeat("─", w)))
	}

	// Data rows
	for _, row := range t.rows {
		b.WriteByte('\n')
		for i, col := range t.columns {
			if i > 0 {
				b.WriteString(t.gap)
			}
			cell := Truncate(row[i], col.MaxW)
			if col.Align == AlignRight {
				cell = PadLeft(cell, widths[i])
			} else {
				cell = PadRight(cell, widths[i])
			}
			b.WriteString(Value.Render(cell))
		}
	}

	return b.String()
}

func (t *Table) computeWidths() []int {
	widths := make([]int, len(t.columns))
	for i, col := range t.columns {
		w := VisualWidth(Truncate(col.Header, col.MaxW))
		if w > widths[i] {
			widths[i] = w
		}
	}

	for _, row := range t.rows {
		for i, col := range t.columns {
			w := VisualWidth(Truncate(row[i], col.MaxW))
			if w > widths[i] {
				widths[i] = w
			}
		}
	}
	return widths
}

// Split renders the table into separate header (titles + divider) and body strings
// so a pager can keep the header sticky while scrolling rows.
func (t *Table) Split() (header, body string) {
	full := t.String()
	lines := strings.Split(full, "\n")
	if len(lines) <= 2 {
		return full, ""
	}
	return strings.Join(lines[:2], "\n"), strings.Join(lines[2:], "\n")
}
