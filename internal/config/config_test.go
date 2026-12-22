package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestResolveLocalDBPathPriority(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "xdg-data"))

	// 1. Default XDG fallback when neither config nor env is set.
	t.Setenv("LOCAL_DB_PATH", "")
	gotPath, gotSource := resolveLocalDBPath("")
	wantDefault := filepath.Join(home, "xdg-data", "scrobbles", "scrobbles.db")
	if gotPath != wantDefault || gotSource != "default" {
		t.Fatalf("default fallback = (%q, %q), want (%q, %q)", gotPath, gotSource, wantDefault, "default")
	}

	// 2. LOCAL_DB_PATH env overrides XDG default.
	envPath := filepath.Join(home, "env.db")
	t.Setenv("LOCAL_DB_PATH", envPath)
	gotPath, gotSource = resolveLocalDBPath("")
	if gotPath != envPath || gotSource != "LOCAL_DB_PATH env" {
		t.Fatalf("env fallback = (%q, %q), want (%q, %q)", gotPath, gotSource, envPath, "LOCAL_DB_PATH env")
	}

	// 3. config.json db.path overrides LOCAL_DB_PATH env and expands ~/.
	gotPath, gotSource = resolveLocalDBPath("~/custom/scrobbles.db")
	wantCfg := filepath.Join(home, "custom", "scrobbles.db")
	if gotPath != wantCfg || gotSource != "config.json" {
		t.Fatalf("config override = (%q, %q), want (%q, %q)", gotPath, gotSource, wantCfg, "config.json")
	}
}

func TestConfigSetDBPathAndNoAccidentalPersist(t *testing.T) {
	tmp := t.TempDir()
	cfgPath := filepath.Join(tmp, "config.json")
	t.Setenv("LOCAL_DB_PATH", filepath.Join(tmp, "from-env.db"))

	c := &Config{
		ConfigFilePath: cfgPath,
		Source:         "LISTENBRAINZ",
	}
	c.LocalDBPath, c.LocalDBSource = resolveLocalDBPath(c.DB.Path)

	// Setting an unrelated key must NOT persist LOCAL_DB_PATH env into config.json.
	if err := c.Set("source", "TEALFM"); err != nil {
		t.Fatalf("Set(source) error: %v", err)
	}
	fc, err := ReadFileConfig(cfgPath)
	if err != nil {
		t.Fatalf("ReadFileConfig error: %v", err)
	}
	if fc.DB != nil && fc.DB.Path != "" {
		t.Fatalf("unexpected persisted db.path %q after unrelated Set", fc.DB.Path)
	}

	// Setting via local_db_path alias writes db.path and overrides env.
	customPath := filepath.Join(tmp, "custom.db")
	if err := c.Set("local_db_path", customPath); err != nil {
		t.Fatalf("Set(local_db_path) error: %v", err)
	}
	if c.LocalDBPath != customPath || c.LocalDBSource != "config.json" {
		t.Fatalf("after Set(local_db_path): got (%q, %q)", c.LocalDBPath, c.LocalDBSource)
	}
	fc, err = ReadFileConfig(cfgPath)
	if err != nil {
		t.Fatalf("ReadFileConfig error: %v", err)
	}
	if fc.DB == nil || fc.DB.Path != customPath {
		t.Fatalf("persisted db.path = %+v, want %q", fc.DB, customPath)
	}

	// Clearing db.path= removes it from JSON (omitempty) and falls back to env.
	if err := c.Set("db.path", ""); err != nil {
		t.Fatalf("Set(db.path, \"\") error: %v", err)
	}
	wantEnv := filepath.Join(tmp, "from-env.db")
	if c.LocalDBPath != wantEnv || c.LocalDBSource != "LOCAL_DB_PATH env" {
		t.Fatalf("after clearing db.path: got (%q, %q), want (%q, %q)", c.LocalDBPath, c.LocalDBSource, wantEnv, "LOCAL_DB_PATH env")
	}

	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("ReadFile error: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("Unmarshal raw JSON error: %v", err)
	}
	if _, exists := m["db"]; exists {
		t.Fatalf("expected db key to be omitted when cleared, got JSON: %s", string(raw))
	}
}
