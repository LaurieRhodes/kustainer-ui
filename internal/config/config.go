// Package config handles application configuration.
package config

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Config holds application configuration.
type Config struct {
	KustoURL       string `json:"kusto_url"`
	Port           string `json:"port"`
	Env            string `json:"env"`
	SharedDataPath string `json:"shared_data_path"`
	DataDir        string `json:"data_dir"`
	Version        string `json:"-"` // Build version (injected via ldflags, not persisted)
}

// Load returns configuration from environment variables, config file, or defaults.
// Never prompts, never fails — safe for containers.
func Load() (*Config, error) {
	cfg := defaults()

	// Layer 1: config.json (if exists — backward compat for local dev)
	if fileCfg, err := loadFromFile(); err == nil {
		merge(cfg, fileCfg)
		log.Printf("Loaded configuration from %s", configFilePath)
	}

	// Layer 2: Environment variables (always win — container standard)
	mergeEnv(cfg)

	// Expand ~ in paths (so config.json can use "~/.kustainer")
	cfg.DataDir = expandHome(cfg.DataDir)
	cfg.SharedDataPath = expandHome(cfg.SharedDataPath)

	// Ensure data directory exists
	if err := os.MkdirAll(cfg.DataDir, 0700); err != nil {
		return nil, fmt.Errorf("create data directory %s: %w", cfg.DataDir, err)
	}

	// Also set SharedDataPath if not explicitly configured
	if cfg.SharedDataPath == "" {
		cfg.SharedDataPath = cfg.DataDir
	}

	return cfg, nil
}

// defaults returns production-ready defaults.
func defaults() *Config {
	return &Config{
		KustoURL:       "http://localhost:9080",
		Port:           "3000",
		Env:            "production",
		SharedDataPath: "",
		DataDir:        defaultDataDir(),
	}
}

// defaultDataDir returns the platform-appropriate state directory.
// Container: /data/state (if /data exists and is writable)
// Local:     ~/.kustainer
func defaultDataDir() string {
	// Check for container-style /data directory
	if info, err := os.Stat("/data"); err == nil && info.IsDir() {
		stateDir := "/data/state"
		if err := os.MkdirAll(stateDir, 0700); err == nil {
			return stateDir
		}
	}

	// Fall back to home directory
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".kustainer")
	}

	// Last resort
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("APPDATA"), "kustainer")
	}
	return "/tmp/kustainer"
}

const configFilePath = "config.json"

// loadFromFile loads configuration from config.json file.
func loadFromFile() (*Config, error) {
	data, err := os.ReadFile(configFilePath)
	if err != nil {
		return nil, err
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}

	return &cfg, nil
}

// merge applies non-empty values from src onto dst.
func merge(dst, src *Config) {
	if src.KustoURL != "" {
		dst.KustoURL = src.KustoURL
	}
	if src.Port != "" {
		dst.Port = src.Port
	}
	if src.Env != "" {
		dst.Env = src.Env
	}
	if src.SharedDataPath != "" {
		dst.SharedDataPath = src.SharedDataPath
	}
	if src.DataDir != "" {
		dst.DataDir = src.DataDir
	}
}

// mergeEnv applies environment variable overrides.
func mergeEnv(cfg *Config) {
	if v := os.Getenv("KUSTO_URL"); v != "" {
		cfg.KustoURL = v
	}
	if v := os.Getenv("PORT"); v != "" {
		cfg.Port = v
	}
	if v := os.Getenv("ENV"); v != "" {
		cfg.Env = v
	}
	if v := os.Getenv("DATA_PATH"); v != "" {
		cfg.SharedDataPath = v
	}
	if v := os.Getenv("STATE_DIR"); v != "" {
		cfg.DataDir = v
	}
}

// Update saves new configuration to file.
func (c *Config) Update(kustoURL, port, env string) error {
	if kustoURL != "" {
		c.KustoURL = kustoURL
	}
	if port != "" {
		c.Port = port
	}
	if env != "" {
		c.Env = env
	}

	return saveToFile(c)
}

// saveToFile saves configuration to config.json file.
func saveToFile(cfg *Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(configFilePath, data, 0644)
}

// expandHome replaces a leading ~ with the user's home directory.
func expandHome(path string) string {
	if !strings.HasPrefix(path, "~") {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	return filepath.Join(home, path[1:])
}
