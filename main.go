// YAGPMB is a port of YAGPDB (Yet Another General Purpose Discord Bot) for the Mooted platform.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/nebuff/mooted-go"
	"yagpmb/internal/bot"
	"yagpmb/internal/config"
	"yagpmb/internal/store"
)

func main() {
	os.Exit(run())
}

func run() int {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "yagpmb:", err)
		return 1
	}

	level := slog.LevelInfo
	switch cfg.LogLevel {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(logger)

	db, err := store.Open(cfg.DBPath)
	if err != nil {
		logger.Error("could not open the SQLite database", "path", cfg.DBPath, "err", err)
		return 1
	}
	defer db.Close()

	logger.Info("starting YAGPMB", "api_base", cfg.MootedAPIBase, "db_path", cfg.DBPath, "log_level", cfg.LogLevel)

	api := mooted.New(cfg.MootedBotToken, mooted.WithBaseURL(cfg.MootedAPIBase))
	b := bot.New(cfg, api, db, logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := b.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		logger.Error("YAGPMB stopped with an error", "err", err)
		return 1
	}
	logger.Info("YAGPMB stopped")
	return 0
}
