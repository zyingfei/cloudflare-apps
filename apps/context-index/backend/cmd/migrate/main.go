package main

import (
	"log/slog"
	"os"

	"contextindex/backend/internal/config"
	"contextindex/backend/internal/database"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("load config", "error", err)
		os.Exit(1)
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	if err := database.Migrate(cfg.MigrationsDir, cfg.DatabaseURL); err != nil {
		logger.Error("migrate database", "error", err)
		os.Exit(1)
	}

	logger.Info("database migrations applied", "dir", cfg.MigrationsDir)
}
