package output

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// Format defines the global output rendering mode for query commands.
type Format string

const (
	FormatTable Format = "table"
	FormatJSON  Format = "json"
	FormatCSV   Format = "csv"
)

// Period represents the optional time window metadata attached to a JSON Envelope.
type Period struct {
	Label string `json:"label,omitempty"`
	From  string `json:"from,omitempty"`
	To    string `json:"to,omitempty"`
}

// Envelope wraps JSON command output in a consistent schema for scripts and integrations.
type Envelope struct {
	Command string  `json:"command"`
	Period  *Period `json:"period,omitempty"`
	Data    any     `json:"data"`
}

// ParseFormat validates and resolves --format and --json flags.
func ParseFormat(raw string, jsonShorthand bool) (Format, error) {
	f := Format(strings.ToLower(strings.TrimSpace(raw)))
	if f == "" {
		f = FormatTable
	}

	switch f {
	case FormatTable, FormatJSON, FormatCSV:
	default:
		return "", fmt.Errorf("invalid --format %q (expected table, json, or csv)", raw)
	}

	if jsonShorthand {
		if f != FormatTable && f != FormatJSON {
			return "", fmt.Errorf("--json cannot be combined with --format %s", f)
		}
		return FormatJSON, nil
	}

	return f, nil
}

// WriteJSON encodes v as pretty-printed JSON into w.
func WriteJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// WriteEnvelope encodes a standard JSON Envelope into w.
func WriteEnvelope(w io.Writer, command string, period *Period, data any) error {
	return WriteJSON(w, Envelope{
		Command: command,
		Period:  period,
		Data:    data,
	})
}

// WriteCSV writes tabular headers and rows to w using RFC 4180 escaping.
func WriteCSV(w io.Writer, headers []string, rows [][]string) error {
	cw := csv.NewWriter(w)
	if len(headers) > 0 {
		if err := cw.Write(headers); err != nil {
			return err
		}
	}
	for _, row := range rows {
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// UnsupportedCSVError returns a consistent error for commands that cannot render flat CSV.
func UnsupportedCSVError(command string) error {
	return fmt.Errorf("csv format is not supported for %q; use --format json or --format table", command)
}
