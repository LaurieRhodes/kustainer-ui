package config

import (
	"os"
	"testing"
)

func TestDefaults(t *testing.T) {
	cfg := defaults()

	if cfg.KustoURL != "http://localhost:9080" {
		t.Errorf("KustoURL default: got %q, want %q", cfg.KustoURL, "http://localhost:9080")
	}
	if cfg.Port != "3000" {
		t.Errorf("Port default: got %q, want %q", cfg.Port, "3000")
	}
	if cfg.Env != "production" {
		t.Errorf("Env default: got %q, want %q", cfg.Env, "production")
	}
	if cfg.DataDir == "" {
		t.Error("DataDir default should not be empty")
	}
}

func TestEnvOverrides(t *testing.T) {
	// Set env vars
	os.Setenv("KUSTO_URL", "http://kustainer:8080")
	os.Setenv("PORT", "8888")
	os.Setenv("ENV", "development")
	os.Setenv("STATE_DIR", "/tmp/test-kustainer-state")
	os.Setenv("DATA_PATH", "/tmp/test-kustainer-data")
	defer func() {
		os.Unsetenv("KUSTO_URL")
		os.Unsetenv("PORT")
		os.Unsetenv("ENV")
		os.Unsetenv("STATE_DIR")
		os.Unsetenv("DATA_PATH")
	}()

	cfg := defaults()
	mergeEnv(cfg)

	if cfg.KustoURL != "http://kustainer:8080" {
		t.Errorf("KUSTO_URL override: got %q, want %q", cfg.KustoURL, "http://kustainer:8080")
	}
	if cfg.Port != "8888" {
		t.Errorf("PORT override: got %q, want %q", cfg.Port, "8888")
	}
	if cfg.Env != "development" {
		t.Errorf("ENV override: got %q, want %q", cfg.Env, "development")
	}
	if cfg.DataDir != "/tmp/test-kustainer-state" {
		t.Errorf("STATE_DIR override: got %q, want %q", cfg.DataDir, "/tmp/test-kustainer-state")
	}
	if cfg.SharedDataPath != "/tmp/test-kustainer-data" {
		t.Errorf("DATA_PATH override: got %q, want %q", cfg.SharedDataPath, "/tmp/test-kustainer-data")
	}
}

func TestEnvOverridesPartial(t *testing.T) {
	// Only set one env var — others should keep defaults
	os.Setenv("KUSTO_URL", "http://remote:9080")
	defer os.Unsetenv("KUSTO_URL")

	cfg := defaults()
	mergeEnv(cfg)

	if cfg.KustoURL != "http://remote:9080" {
		t.Errorf("KUSTO_URL: got %q, want %q", cfg.KustoURL, "http://remote:9080")
	}
	if cfg.Port != "3000" {
		t.Errorf("Port should remain default: got %q, want %q", cfg.Port, "3000")
	}
}

func TestMerge(t *testing.T) {
	dst := defaults()
	src := &Config{
		KustoURL: "http://from-file:9080",
		Port:     "4000",
		// Env left empty — should not overwrite
	}

	merge(dst, src)

	if dst.KustoURL != "http://from-file:9080" {
		t.Errorf("KustoURL merge: got %q, want %q", dst.KustoURL, "http://from-file:9080")
	}
	if dst.Port != "4000" {
		t.Errorf("Port merge: got %q, want %q", dst.Port, "4000")
	}
	if dst.Env != "production" {
		t.Errorf("Env should be unchanged: got %q, want %q", dst.Env, "production")
	}
}

func TestEnvOverridesFileConfig(t *testing.T) {
	// Simulates: config.json sets KustoURL, env var overrides it
	cfg := defaults()

	fileCfg := &Config{KustoURL: "http://from-file:9080"}
	merge(cfg, fileCfg)

	os.Setenv("KUSTO_URL", "http://from-env:8080")
	defer os.Unsetenv("KUSTO_URL")
	mergeEnv(cfg)

	if cfg.KustoURL != "http://from-env:8080" {
		t.Errorf("Env should override file: got %q, want %q", cfg.KustoURL, "http://from-env:8080")
	}
}
