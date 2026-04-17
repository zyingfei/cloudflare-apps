package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"contextindex/backend/internal/app"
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

	db, err := database.Open(cfg.DatabaseURL)
	if err != nil {
		logger.Error("open database", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := app.SyncKnowledgeBase(ctx, db, logger, cfg.GitHubToken); err != nil {
		logger.Error("sync knowledge base", "error", err)
		os.Exit(1)
	}

	logger.Info("knowledge base sync complete")
}
