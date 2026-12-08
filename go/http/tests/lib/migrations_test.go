package lib_test

import (
	"context"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/vinnedev/boilerplates/go/http/lib"
	"github.com/vinnedev/boilerplates/go/http/tests/testdatabase"
)

const selectSchema = `
	SELECT table_name || '.' || column_name || ':' || data_type || ':' || is_nullable
	FROM information_schema.columns
	WHERE table_schema = 'public'
	ORDER BY table_name, ordinal_position
`

const selectConstraints = `
	SELECT conname
	FROM pg_constraint
	WHERE connamespace = 'public'::regnamespace
	ORDER BY conname
`

func TestMigrations(t *testing.T) {
	pool := testdatabase.Connect(t, testdatabase.StartEmpty(t))
	ctx := t.Context()

	if err := lib.ApplyMigrations(ctx, pool); err != nil {
		t.Fatalf("ApplyMigrations() on an empty database error = %v, want nil", err)
	}

	wantVersions := []string{"0001_create_items"}
	wantSchema := queryStrings(ctx, t, pool, selectSchema)
	wantConstraints := queryStrings(ctx, t, pool, selectConstraints)

	if _, err := pool.Exec(ctx, "INSERT INTO items (name) VALUES ($1)", "kept"); err != nil {
		t.Fatalf("insert fixture: %v", err)
	}

	t.Run("replay_changes_nothing", func(t *testing.T) {
		if err := lib.ApplyMigrations(ctx, pool); err != nil {
			t.Fatalf("ApplyMigrations() replay error = %v, want nil", err)
		}

		assertStrings(ctx, t, pool, "SELECT version FROM schema_migrations ORDER BY version", wantVersions)
		assertStrings(ctx, t, pool, selectSchema, wantSchema)
		assertStrings(ctx, t, pool, selectConstraints, wantConstraints)
		assertStrings(ctx, t, pool, "SELECT name FROM items ORDER BY id", []string{"kept"})
	})

	t.Run("concurrent_runners_serialize", func(t *testing.T) {
		failures := make(chan error, 4)

		for range cap(failures) {
			go func() {
				failures <- lib.ApplyMigrations(ctx, pool)
			}()
		}

		for range cap(failures) {
			if err := <-failures; err != nil {
				t.Errorf("ApplyMigrations() concurrent error = %v, want nil", err)
			}
		}

		assertStrings(ctx, t, pool, "SELECT version FROM schema_migrations ORDER BY version", wantVersions)
	})

	t.Run("revert_then_apply_restores_schema", func(t *testing.T) {
		reverted, err := lib.RevertMigration(ctx, pool)
		if err != nil {
			t.Fatalf("RevertMigration() error = %v, want nil", err)
		}

		if reverted != wantVersions[0] {
			t.Errorf("RevertMigration() = %q, want %q", reverted, wantVersions[0])
		}

		assertStrings(ctx, t, pool, "SELECT version FROM schema_migrations ORDER BY version", []string{})
		assertStrings(ctx, t, pool, "SELECT to_regclass('public.items') IS NULL", []string{"true"})

		reverted, err = lib.RevertMigration(ctx, pool)
		if err != nil || reverted != "" {
			t.Errorf("RevertMigration() with nothing applied = %q, %v, want \"\", nil", reverted, err)
		}

		if err := lib.ApplyMigrations(ctx, pool); err != nil {
			t.Fatalf("ApplyMigrations() after revert error = %v, want nil", err)
		}

		assertStrings(ctx, t, pool, selectSchema, wantSchema)
		assertStrings(ctx, t, pool, selectConstraints, wantConstraints)
	})
}

func assertStrings(ctx context.Context, t *testing.T, pool *pgxpool.Pool, statement string, want []string) {
	t.Helper()

	if diff := cmp.Diff(want, queryStrings(ctx, t, pool, statement)); diff != "" {
		t.Errorf("%s mismatch (-want +got):\n%s", statement, diff)
	}
}

func queryStrings(ctx context.Context, t *testing.T, pool *pgxpool.Pool, statement string) []string {
	t.Helper()

	rows, err := pool.Query(ctx, statement)
	if err != nil {
		t.Fatalf("query %s: %v", statement, err)
	}

	values, err := pgx.CollectRows(rows, pgx.RowTo[any])
	if err != nil {
		t.Fatalf("collect %s: %v", statement, err)
	}

	texts := make([]string, 0, len(values))
	for _, value := range values {
		texts = append(texts, toText(value))
	}

	return texts
}

func toText(value any) string {
	if flag, ok := value.(bool); ok {
		return map[bool]string{true: "true", false: "false"}[flag]
	}

	text, _ := value.(string)

	return text
}
