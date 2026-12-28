package config

import "testing"

func clearConfigEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"MOOTED_BOT_TOKEN", "MOOTED_API_BASE", "DB_PATH", "LOG_LEVEL"} {
		t.Setenv(k, "")
	}
}

func TestLoadDefaults(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("MOOTED_BOT_TOKEN", "test-token")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.MootedAPIBase != DefaultAPIBase {
		t.Errorf("API base = %q, want %q", cfg.MootedAPIBase, DefaultAPIBase)
	}
	if cfg.DBPath != DefaultDBPath {
		t.Errorf("DB path = %q, want %q", cfg.DBPath, DefaultDBPath)
	}
	if cfg.LogLevel != "info" {
		t.Errorf("log level = %q, want info", cfg.LogLevel)
	}
}

func TestLoadOverridesAndErrors(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("MOOTED_BOT_TOKEN", "tok")
	t.Setenv("MOOTED_API_BASE", "https://example.test/api/v1/")
	t.Setenv("DB_PATH", "/tmp/x.db")
	t.Setenv("LOG_LEVEL", "DEBUG")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.MootedAPIBase != "https://example.test/api/v1" || cfg.DBPath != "/tmp/x.db" || cfg.LogLevel != "debug" {
		t.Fatalf("unexpected config: %+v", cfg)
	}

	clearConfigEnv(t)
	if _, err := Load(); err == nil {
		t.Error("missing token must be an error")
	}

	t.Setenv("MOOTED_BOT_TOKEN", "tok")
	t.Setenv("LOG_LEVEL", "verbose")
	if _, err := Load(); err == nil {
		t.Error("invalid log level must be an error")
	}
}
