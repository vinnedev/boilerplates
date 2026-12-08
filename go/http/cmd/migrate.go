package main

import (
	"context"
	"log/slog"

	"github.com/vinnedev/boilerplates/go/http/config"
	"github.com/vinnedev/boilerplates/go/http/lib"
)

func runMigrate(ctx context.Context, configuration config.Config) error {
	pool, err := lib.OpenPool(ctx, configuration.Database.MigrationURL, configuration.Database)
	if err != nil {
		return err
	}

	defer pool.Close()

	if err := lib.ApplyMigrations(ctx, pool); err != nil {
		return err
	}

	slog.InfoContext(ctx, "migrations applied")

	return nil
}

func runRollback(ctx context.Context, configuration config.Config) error {
	pool, err := lib.OpenPool(ctx, configuration.Database.MigrationURL, configuration.Database)
	if err != nil {
		return err
	}

	defer pool.Close()

	version, err := lib.RevertMigration(ctx, pool)
	if err != nil {
		return err
	}

	if version == "" {
		slog.InfoContext(ctx, "no migration to revert")

		return nil
	}

	slog.InfoContext(ctx, "migration reverted", slog.String("version", version))

	return nil
}
