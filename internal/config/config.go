package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/joho/godotenv"

	"github.com/mbagusaditya/scrobbles-cli/internal/provider"
)

// AppEnvironment is overridden at build time via -ldflags for release builds.
// Valid values: "development" (default) | "production".
var AppEnvironment = "development"

// IsProduction reports whether the binary was built in production mode.
func IsProduction() bool {
	return strings.EqualFold(strings.TrimSpace(AppEnvironment), "production")
}

type ListenBrainzConfig struct {
	Username string `json:"username"`
	Token    string `json:"token"`
}

type TealFMConfig struct {
	Identifier string `json:"identifier"`
	PDSURL     string `json:"pds_url"`
}

type RockskyConfig struct {
	Identifier string `json:"identifier"`
	PDSURL     string `json:"pds_url"`
}

type LastFMConfig struct {
	Username     string `json:"username"`
	APIKey       string `json:"api_key"`
	SharedSecret string `json:"shared_secret,omitempty"`
}

type DBConfig struct {
	Path string `json:"path,omitempty"`
}

type TursoConfig struct {
	URL       string `json:"url,omitempty"`
	AuthToken string `json:"auth_token,omitempty"`
}

type FileConfig struct {
	Source       string             `json:"source"`
	DB           *DBConfig          `json:"db,omitempty"`
	Turso        *TursoConfig       `json:"turso,omitempty"`
	ListenBrainz ListenBrainzConfig `json:"listenbrainz"`
	TealFM       TealFMConfig       `json:"tealfm"`
	Rocksky      RockskyConfig      `json:"rocksky"`
	LastFM       LastFMConfig       `json:"lastfm"`
}

type Config struct {
	ConfigFilePath    string
	LocalDBPath       string
	LocalDBSource     string
	DatabaseURL       string
	DatabaseAuthToken string

	Source       string
	DB           DBConfig
	Turso        TursoConfig
	ListenBrainz ListenBrainzConfig
	TealFM       TealFMConfig
	Rocksky      RockskyConfig
	LastFM       LastFMConfig
}

// DefaultConfigPath returns the OS-native config.json path (via os.UserConfigDir).
func DefaultConfigPath() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("failed to resolve user config directory: %w", err)
	}
	return filepath.Join(configDir, "scrobbles", "config.json"), nil
}

// Load reads runtime configuration.
//   - production: config.json only (no .env loading, no app env var overrides).
//   - development: loads .env / config.env, env first -> config.json fallback.
func Load() (*Config, error) {
	if !IsProduction() {
		loadEnvironment()
	}

	cfgPath, err := DefaultConfigPath()
	if err != nil {
		return nil, err
	}

	fileCfg, err := ReadFileConfig(cfgPath)
	if err != nil {
		return nil, err
	}

	var dbCfg DBConfig
	if fileCfg.DB != nil {
		dbCfg = *fileCfg.DB
	}
	var tursoCfg TursoConfig
	if fileCfg.Turso != nil {
		tursoCfg = *fileCfg.Turso
	}

	cfg := &Config{
		ConfigFilePath: cfgPath,
		Source:         strings.ToUpper(strings.TrimSpace(fileCfg.Source)),
		DB:             dbCfg,
		Turso:          tursoCfg,
		ListenBrainz:   fileCfg.ListenBrainz,
		TealFM:         fileCfg.TealFM,
		Rocksky:        fileCfg.Rocksky,
		LastFM:         fileCfg.LastFM,
	}

	if !IsProduction() {
		applyEnvOverrides(cfg)
	}

	cfg.LocalDBPath, cfg.LocalDBSource = resolveLocalDBPath(cfg.DB.Path, !IsProduction())
	cfg.DatabaseURL = strings.TrimSpace(cfg.Turso.URL)
	cfg.DatabaseAuthToken = strings.TrimSpace(cfg.Turso.AuthToken)

	if cfg.Source == "" {
		cfg.Source = provider.SourceListenBrainz
	}

	return cfg, nil
}

// ReadFileConfig loads FileConfig from disk, returning defaults if the file does not exist yet.
func ReadFileConfig(path string) (FileConfig, error) {
	fc := FileConfig{
		Source: provider.SourceListenBrainz,
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fc, nil
		}
		return fc, fmt.Errorf("failed to read %s: %w", path, err)
	}

	if len(strings.TrimSpace(string(data))) == 0 {
		return fc, nil
	}

	if err := json.Unmarshal(data, &fc); err != nil {
		return fc, fmt.Errorf("failed to parse %s: %w", path, err)
	}

	if strings.TrimSpace(fc.Source) == "" {
		fc.Source = provider.SourceListenBrainz
	}
	return fc, nil
}

// Save writes the active provider configuration back to config.json.
func (c *Config) Save() error {
	path := c.ConfigFilePath
	if path == "" {
		var err error
		path, err = DefaultConfigPath()
		if err != nil {
			return err
		}
		c.ConfigFilePath = path
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}

	var dbCfg *DBConfig
	if p := strings.TrimSpace(c.DB.Path); p != "" {
		dbCfg = &DBConfig{Path: p}
	}

	var tursoCfg *TursoConfig
	tursoURL := strings.TrimSpace(c.Turso.URL)
	tursoToken := strings.TrimSpace(c.Turso.AuthToken)
	if tursoURL != "" || tursoToken != "" {
		tursoCfg = &TursoConfig{
			URL:       tursoURL,
			AuthToken: tursoToken,
		}
	}

	fc := FileConfig{
		Source:       strings.ToUpper(strings.TrimSpace(c.Source)),
		DB:           dbCfg,
		Turso:        tursoCfg,
		ListenBrainz: c.ListenBrainz,
		TealFM:       c.TealFM,
		Rocksky:      c.Rocksky,
		LastFM:       c.LastFM,
	}

	data, err := json.MarshalIndent(fc, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to encode config JSON: %w", err)
	}
	data = append(data, '\n')

	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("failed to write %s: %w", path, err)
	}
	return nil
}

// Set updates a configuration field by key and persists it to disk.
func (c *Config) Set(key, value string) error {
	normKey := strings.ToLower(strings.TrimSpace(key))
	val := strings.TrimSpace(value)

	switch normKey {
	case "source", "scrobble_source":
		upper := strings.ToUpper(val)
		switch upper {
		case provider.SourceListenBrainz, provider.SourceTealFM, provider.SourceRocksky, provider.SourceLastFM:
			c.Source = upper
		default:
			return fmt.Errorf("unsupported source %q (valid options: LISTENBRAINZ, TEALFM, ROCKSKY, LASTFM)", value)
		}
	case "db.path", "local_db_path":
		c.DB.Path = val
		c.LocalDBPath, c.LocalDBSource = resolveLocalDBPath(c.DB.Path, !IsProduction())
	case "turso.url", "turso_database_url", "database_url":
		c.Turso.URL = val
		c.DatabaseURL = val
	case "turso.auth_token", "turso_auth_token", "database_auth_token":
		c.Turso.AuthToken = val
		c.DatabaseAuthToken = val
	case "listenbrainz.username", "listenbrainz_username":
		c.ListenBrainz.Username = val
	case "listenbrainz.token", "listenbrainz_token":
		c.ListenBrainz.Token = val
	case "tealfm.identifier", "tealfm_identifier":
		c.TealFM.Identifier = val
	case "tealfm.pds_url", "tealfm_pds_url":
		c.TealFM.PDSURL = val
	case "rocksky.identifier", "rocksky_identifier":
		c.Rocksky.Identifier = val
	case "rocksky.pds_url", "rocksky_pds_url":
		c.Rocksky.PDSURL = val
	case "lastfm.username", "lastfm_username":
		c.LastFM.Username = val
	case "lastfm.api_key", "lastfm_api_key":
		c.LastFM.APIKey = val
	case "lastfm.shared_secret", "lastfm_shared_secret":
		c.LastFM.SharedSecret = val
	default:
		return fmt.Errorf("unknown configuration key %q", key)
	}

	return c.Save()
}

// ValidateRemote checks Turso credentials lazily when running `scrobbles db` commands.
func (c *Config) ValidateRemote() error {
	var missing []string
	if strings.TrimSpace(c.DatabaseURL) == "" {
		missing = append(missing, "turso.url")
	}
	if strings.TrimSpace(c.DatabaseAuthToken) == "" {
		missing = append(missing, "turso.auth_token")
	}
	if len(missing) > 0 {
		return fmt.Errorf("incomplete Turso configuration (required for push/pull): %s", strings.Join(missing, ", "))
	}
	return nil
}

// applyEnvOverrides applies non-empty env vars on top of config.json (development mode only).
func applyEnvOverrides(cfg *Config) {
	if v := firstNonEmptyEnv("SOURCE", "SCROBBLE_SOURCE"); v != "" {
		cfg.Source = strings.ToUpper(v)
	}
	if v := firstNonEmptyEnv("TURSO_DATABASE_URL", "DATABASE_URL"); v != "" {
		cfg.Turso.URL = v
	}
	if v := firstNonEmptyEnv("TURSO_AUTH_TOKEN", "DATABASE_AUTH_TOKEN"); v != "" {
		cfg.Turso.AuthToken = v
	}
	if v := strings.TrimSpace(os.Getenv("LISTENBRAINZ_USERNAME")); v != "" {
		cfg.ListenBrainz.Username = v
	}
	if v := strings.TrimSpace(os.Getenv("LISTENBRAINZ_TOKEN")); v != "" {
		cfg.ListenBrainz.Token = v
	}
	if v := strings.TrimSpace(os.Getenv("TEALFM_IDENTIFIER")); v != "" {
		cfg.TealFM.Identifier = v
	}
	if v := strings.TrimSpace(os.Getenv("TEALFM_PDS_URL")); v != "" {
		cfg.TealFM.PDSURL = v
	}
	if v := strings.TrimSpace(os.Getenv("ROCKSKY_IDENTIFIER")); v != "" {
		cfg.Rocksky.Identifier = v
	}
	if v := strings.TrimSpace(os.Getenv("ROCKSKY_PDS_URL")); v != "" {
		cfg.Rocksky.PDSURL = v
	}
	if v := strings.TrimSpace(os.Getenv("LASTFM_USERNAME")); v != "" {
		cfg.LastFM.Username = v
	}
	if v := strings.TrimSpace(os.Getenv("LASTFM_API_KEY")); v != "" {
		cfg.LastFM.APIKey = v
	}
	if v := strings.TrimSpace(os.Getenv("LASTFM_SHARED_SECRET")); v != "" {
		cfg.LastFM.SharedSecret = v
	}
}

func firstNonEmptyEnv(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

func resolveLocalDBPath(fileDBPath string, allowEnv bool) (string, string) {
	if allowEnv {
		if p := strings.TrimSpace(os.Getenv("LOCAL_DB_PATH")); p != "" {
			return expandHomePath(p), "LOCAL_DB_PATH env"
		}
	}
	if p := strings.TrimSpace(fileDBPath); p != "" {
		return expandHomePath(p), "config.json"
	}
	return resolveDefaultLocalDBPath(runtime.GOOS, os.Getenv("XDG_DATA_HOME"), userConfigDirOrEmpty(), userHomeDirOrEmpty(), fileExists)
}

func resolveDefaultLocalDBPath(goos, xdgDataHome, configDir, homeDir string, exists func(string) bool) (string, string) {
	legacyPath := legacyLocalDBPath(xdgDataHome, homeDir)

	switch goos {
	case "windows", "darwin":
		if configDir != "" {
			nativePath := filepath.Join(configDir, "scrobbles", "scrobbles.db")
			if !exists(nativePath) && legacyPath != "" && exists(legacyPath) {
				return legacyPath, "default, legacy"
			}
			return nativePath, "default"
		}
		if legacyPath != "" {
			return legacyPath, "default"
		}
		return "scrobbles.db", "default"
	default:
		if legacyPath != "" {
			return legacyPath, "default"
		}
		return "scrobbles.db", "default"
	}
}

func legacyLocalDBPath(xdgDataHome, homeDir string) string {
	dataHome := strings.TrimSpace(xdgDataHome)
	if dataHome == "" && homeDir != "" {
		dataHome = filepath.Join(homeDir, ".local", "share")
	}
	if dataHome != "" {
		return filepath.Join(dataHome, "scrobbles", "scrobbles.db")
	}
	return ""
}

func userConfigDirOrEmpty() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return dir
}

func userHomeDirOrEmpty() string {
	dir, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return dir
}

func fileExists(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func expandHomePath(p string) string {
	if p == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			return home
		}
		return p
	}
	if strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, p[2:])
		}
	}
	return p
}

func loadEnvironment() {
	if err := godotenv.Load(); err == nil {
		return
	}
	if configDir, err := os.UserConfigDir(); err == nil {
		_ = godotenv.Load(filepath.Join(configDir, "scrobbles", "config.env"))
	}
}
