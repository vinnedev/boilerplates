package database_test

import (
	"sync"
	"testing"

	"github.com/vinnedev/boilerplates/go/event-worker/database"
	"github.com/vinnedev/boilerplates/go/event-worker/tests/testdatabase"
)

func TestApplyMigrationsIsIdempotentAndSafeInParallel(t *testing.T) {
	pool := testdatabase.StartEmpty(t)
	ctx := t.Context()

	var group sync.WaitGroup

	failures := make(chan error, 4)

	for range 4 {
		group.Go(func() {
			if err := database.ApplyMigrations(ctx, pool); err != nil {
				failures <- err
			}
		})
	}

	group.Wait()
	close(failures)

	for err := range failures {
		t.Errorf("ApplyMigrations() in parallel error = %v, want nil", err)
	}

	if err := database.ApplyMigrations(ctx, pool); err != nil {
		t.Fatalf("ApplyMigrations() second run error = %v, want nil", err)
	}

	var applied int

	if err := pool.QueryRow(ctx, "SELECT count(*) FROM schema_migrations").Scan(&applied); err != nil {
		t.Fatalf("count migrations: %v", err)
	}

	if applied < 1 {
		t.Errorf("registered migrations = %d, want at least 1", applied)
	}

	var exists bool

	if err := pool.QueryRow(ctx, "SELECT to_regclass('public.items') IS NOT NULL").Scan(&exists); err != nil {
		t.Fatalf("check items table: %v", err)
	}

	if !exists {
		t.Error("items table does not exist after ApplyMigrations(), want it created")
	}
}
