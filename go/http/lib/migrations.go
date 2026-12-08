package lib

import (
	"context"
	"embed"
	"errors"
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

const (
	migrationLockKey int64 = 7204419653180
	tableLockTimeout       = "15s"
	upSuffix               = ".up.sql"
	downSuffix             = ".down.sql"
)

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

const selectLatestMigration = `
	SELECT version
	FROM schema_migrations
	ORDER BY version DESC
	LIMIT 1
`

const unregisterMigration = `
	DELETE FROM schema_migrations
	WHERE version = $1
`

func ApplyMigrations(ctx context.Context, pool *pgxpool.Pool) error {
	files, err := fs.Glob(migrations, "migrations/*"+upSuffix)
	if err != nil {
		return fmt.Errorf("list migrations: %w", err)
	}

	slices.Sort(files)

	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := lockMigrations(ctx, tx); err != nil {
			return err
		}

		for _, file := range files {
			if err := applyMigration(ctx, tx, file); err != nil {
				return err
			}
		}

		return nil
	})
}

func RevertMigration(ctx context.Context, pool *pgxpool.Pool) (string, error) {
	var reverted string

	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := lockMigrations(ctx, tx); err != nil {
			return err
		}

		version, err := revertLatestMigration(ctx, tx)
		reverted = version

		return err
	})

	return reverted, err
}

func lockMigrations(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", migrationLockKey); err != nil {
		return fmt.Errorf("lock migrations: %w", err)
	}

	if _, err := tx.Exec(ctx, "SELECT set_config('lock_timeout', $1, true)", tableLockTimeout); err != nil {
		return fmt.Errorf("set migration lock timeout: %w", err)
	}

	if _, err := tx.Exec(ctx, createMigrationsTable); err != nil {
		return fmt.Errorf("create migrations table: %w", err)
	}

	return nil
}

func applyMigration(ctx context.Context, tx pgx.Tx, file string) error {
	version := strings.TrimSuffix(path.Base(file), upSuffix)

	tag, err := tx.Exec(ctx, registerMigration, version)
	if err != nil {
		return fmt.Errorf("register migration %s: %w", version, err)
	}

	if tag.RowsAffected() == 0 {
		return nil
	}

	return executeMigration(ctx, tx, file)
}

func revertLatestMigration(ctx context.Context, tx pgx.Tx) (string, error) {
	var version string

	err := tx.QueryRow(ctx, selectLatestMigration).Scan(&version)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}

	if err != nil {
		return "", fmt.Errorf("select latest migration: %w", err)
	}

	if err := executeMigration(ctx, tx, path.Join("migrations", version+downSuffix)); err != nil {
		return "", err
	}

	if _, err := tx.Exec(ctx, unregisterMigration, version); err != nil {
		return "", fmt.Errorf("unregister migration %s: %w", version, err)
	}

	return version, nil
}

func executeMigration(ctx context.Context, tx pgx.Tx, file string) error {
	statement, err := migrations.ReadFile(file)
	if err != nil {
		return fmt.Errorf("read migration %s: %w", file, err)
	}

	if _, err := tx.Exec(ctx, string(statement)); err != nil {
		return fmt.Errorf("execute migration %s: %w", file, err)
	}

	return nil
}
