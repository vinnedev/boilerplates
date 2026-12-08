package database

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrations embed.FS

const migrationLockKey int64 = 4839201765112

const createMigrationsTable = `
	CREATE TABLE IF NOT EXISTS schema_migrations (
		version TEXT PRIMARY KEY,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)
`

const registerMigration = `
	INSERT INTO schema_migrations (version)
	VALUES ($1)
	ON CONFLICT (version) DO NOTHING
`

func ApplyMigrations(ctx context.Context, pool *pgxpool.Pool) error {
	files, err := fs.Glob(migrations, "migrations/*.up.sql")
	if err != nil {
		return fmt.Errorf("list migrations: %w", err)
	}

	slices.Sort(files)

	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", migrationLockKey); err != nil {
			return fmt.Errorf("lock migrations: %w", err)
		}

		if _, err := tx.Exec(ctx, createMigrationsTable); err != nil {
			return fmt.Errorf("create migrations table: %w", err)
		}

		for _, file := range files {
			if err := applyMigration(ctx, tx, file); err != nil {
				return err
			}
		}

		return nil
	})
}

func applyMigration(ctx context.Context, tx pgx.Tx, file string) error {
	version := strings.TrimSuffix(path.Base(file), ".up.sql")

	tag, err := tx.Exec(ctx, registerMigration, version)
	if err != nil {
		return fmt.Errorf("register migration %s: %w", version, err)
	}

	if tag.RowsAffected() == 0 {
		return nil
	}

	statement, err := migrations.ReadFile(file)
	if err != nil {
		return fmt.Errorf("read migration %s: %w", version, err)
	}

	if _, err := tx.Exec(ctx, string(statement)); err != nil {
		return fmt.Errorf("apply migration %s: %w", version, err)
	}

	return nil
}
