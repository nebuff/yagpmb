// Package config loads YAGPMB settings from the environment and an optional .env file.
package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"
)

const (
	DefaultAPIBase = "https://mooted.app/api/v1"
	DefaultDBPath  = "./dev/data/yagpmb.db"
	DefaultLogLvl  = "info"
)

// Config holds every runtime setting of the bot.
type Config struct {
	MootedBotToken string
	MootedAPIBase  string
	DBPath         string
	LogLevel       string
}

// Load reads .env from the current folder (when present) and then the environment.
// Real environment variables win over values in .env.
func Load() (*Config, error) {
	loadDotEnv(".env")

	cfg := &Config{
		MootedBotToken: strings.TrimSpace(os.Getenv("MOOTED_BOT_TOKEN")),
		MootedAPIBase:  strings.TrimSpace(os.Getenv("MOOTED_API_BASE")),
		DBPath:         strings.TrimSpace(os.Getenv("DB_PATH")),
		LogLevel:       strings.ToLower(strings.TrimSpace(os.Getenv("LOG_LEVEL"))),
	}

	if cfg.MootedAPIBase == "" {
		cfg.MootedAPIBase = DefaultAPIBase
	}
	cfg.MootedAPIBase = strings.TrimRight(cfg.MootedAPIBase, "/")

	if cfg.DBPath == "" {
		cfg.DBPath = DefaultDBPath
	}
	if cfg.LogLevel == "" {
		cfg.LogLevel = DefaultLogLvl
	}

	switch cfg.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return nil, fmt.Errorf("LOG_LEVEL must be debug, info, warn or error (got %q)", cfg.LogLevel)
	}

	if cfg.MootedBotToken == "" {
		return nil, errors.New("MOOTED_BOT_TOKEN is required: copy .env.example to .env and set your Mooted bot token")
	}

	return cfg, nil
}

// loadDotEnv reads simple KEY=VALUE lines from path. It never overrides a variable
// that already exists in the environment, so Compose and shell exports win.
func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		if _, exists := os.LookupEnv(key); exists {
			continue
		}
		value = strings.TrimSpace(value)
		if len(value) >= 2 {
			if (value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'') {
				value = value[1 : len(value)-1]
			}
		}
		_ = os.Setenv(key, value)
	}
}
