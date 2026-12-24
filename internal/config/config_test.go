package config

import (
	"path/filepath"
	"testing"
)

func TestResolveDefaultLocalDBPath(t *testing.T) {
	homeDir := "/home/user"
	configDir := "/home/user/AppConfig"
	linuxDefault := filepath.Join(homeDir, ".local", "share", "scrobbles", "scrobbles.db")
	nativeDefault := filepath.Join(configDir, "scrobbles", "scrobbles.db")

	tests := []struct {
		name       string
		goos       string
		xdg        string
		configDir  string
		homeDir    string
		existing   map[string]bool
		wantPath   string
		wantSource string
	}{
		{
			name:       "linux uses xdg home default",
			goos:       "linux",
			xdg:        "",
			configDir:  configDir,
			homeDir:    homeDir,
			wantPath:   linuxDefault,
			wantSource: "default",
		},
		{
			name:       "linux respects XDG_DATA_HOME",
			goos:       "linux",
			xdg:        "/custom/data",
			configDir:  configDir,
			homeDir:    homeDir,
			wantPath:   filepath.Join("/custom/data", "scrobbles", "scrobbles.db"),
			wantSource: "default",
		},
		{
			name:       "windows uses native configDir when neither exists",
			goos:       "windows",
			configDir:  configDir,
			homeDir:    homeDir,
			existing:   map[string]bool{},
			wantPath:   nativeDefault,
			wantSource: "default",
		},
		{
			name:       "windows falls back to legacy when only legacy exists",
			goos:       "windows",
			configDir:  configDir,
			homeDir:    homeDir,
			existing:   map[string]bool{linuxDefault: true},
			wantPath:   linuxDefault,
			wantSource: "default, legacy",
		},
		{
			name:       "windows prefers native when both exist",
			goos:       "windows",
			configDir:  configDir,
			homeDir:    homeDir,
			existing:   map[string]bool{nativeDefault: true, linuxDefault: true},
			wantPath:   nativeDefault,
			wantSource: "default",
		},
		{
			name:       "darwin falls back to legacy when only legacy exists",
			goos:       "darwin",
			configDir:  configDir,
			homeDir:    homeDir,
			existing:   map[string]bool{linuxDefault: true},
			wantPath:   linuxDefault,
			wantSource: "default, legacy",
		},
		{
			name:       "darwin uses native configDir when native exists",
			goos:       "darwin",
			configDir:  configDir,
			homeDir:    homeDir,
			existing:   map[string]bool{nativeDefault: true},
			wantPath:   nativeDefault,
			wantSource: "default",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			existsFn := func(p string) bool {
				return tt.existing[p]
			}
			gotPath, gotSource := resolveDefaultLocalDBPath(tt.goos, tt.xdg, tt.configDir, tt.homeDir, existsFn)
			if gotPath != tt.wantPath {
				t.Errorf("path = %q, want %q", gotPath, tt.wantPath)
			}
			if gotSource != tt.wantSource {
				t.Errorf("source = %q, want %q", gotSource, tt.wantSource)
			}
		})
	}
}
