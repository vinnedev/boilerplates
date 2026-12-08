package main

import (
	"context"
	"log/slog"

	"github.com/vinnedev/boilerplates/go/event-worker/database"
)

func runMigrate(ctx context.Context, logger *slog.Logger) error {
	databaseConfig, err := database.DefaultConfig()
	if err != nil {
		return err
	}

	pool, err := database.Connect(ctx, databaseConfig)
	if err != nil {
		return err
	}

	defer pool.Close()

	if err := database.ApplyMigrations(ctx, pool); err != nil {
		return err
	}

	logger.Info("migrations applied")

	return nil
}
