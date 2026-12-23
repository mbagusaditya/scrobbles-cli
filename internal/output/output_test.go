package output

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestParseFormat(t *testing.T) {
	tests := []struct {
		name          string
		raw           string
		jsonShorthand bool
		want          Format
		wantErr       bool
	}{
		{"default empty", "", false, FormatTable, false},
		{"table trimmed", "  TABLE ", false, FormatTable, false},
		{"json explicit", "json", false, FormatJSON, false},
		{"csv explicit", "csv", false, FormatCSV, false},
		{"json shorthand overrides empty", "", true, FormatJSON, false},
		{"json shorthand with table", "table", true, FormatJSON, false},
		{"json shorthand with json", "json", true, FormatJSON, false},
		{"json shorthand conflicts with csv", "csv", true, "", true},
		{"invalid format", "yaml", false, "", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseFormat(tc.raw, tc.jsonShorthand)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil (format=%q)", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Errorf("ParseFormat(%q, %v) = %q, want %q", tc.raw, tc.jsonShorthand, got, tc.want)
			}
		})
	}
}

func TestWriteEnvelope(t *testing.T) {
	var buf bytes.Buffer
	err := WriteEnvelope(&buf, "stats", &Period{Label: "2026-12", From: "2026-12-01", To: "2026-12-31"}, map[string]int{"plays": 42})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var got Envelope
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("invalid json output: %v", err)
	}
	if got.Command != "stats" {
		t.Errorf("command = %q, want %q", got.Command, "stats")
	}
	if got.Period == nil || got.Period.Label != "2026-12" {
		t.Errorf("period = %+v, want label 2026-12", got.Period)
	}
}

func TestWriteCSV(t *testing.T) {
	var buf bytes.Buffer
	headers := []string{"Artist", "Track", "Plays"}
	rows := [][]string{
		{"MyGO!!!!!", "迷星叫", "12"},
		{"Artist, With Comma", `Track "Quoted"`, "5"},
	}

	if err := WriteCSV(&buf, headers, rows); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := "Artist,Track,Plays\nMyGO!!!!!,迷星叫,12\n\"Artist, With Comma\",\"Track \"\"Quoted\"\"\",5\n"
	if buf.String() != want {
		t.Errorf("csv output:\ngot:\n%s\nwant:\n%s", buf.String(), want)
	}
}

func TestUnsupportedCSVError(t *testing.T) {
	err := UnsupportedCSVError("eras")
	if err == nil || !strings.Contains(err.Error(), "eras") {
		t.Errorf("unexpected error: %v", err)
	}
}
