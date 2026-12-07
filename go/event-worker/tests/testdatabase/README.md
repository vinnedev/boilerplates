# tests/testdatabase

Helper package that starts PostgreSQL with `testcontainers-go`, applies `database.ApplyMigrations` and returns a `*pgxpool.Pool`. It is the only place where tests create a database.

```go
func Start(t *testing.T) *pgxpool.Pool {
	t.Helper()

	if testing.Short() {
		t.Skip("integration test")
	}

	ctx := t.Context()

	container, err := postgres.Run(ctx, "postgres:17-alpine",
		postgres.WithDatabase("app"),
		postgres.WithUsername("app"),
		postgres.WithPassword("app"),
		postgres.BasicWaitStrategies(),
	)
	testcontainers.CleanupContainer(t, container)

	if err != nil {
		t.Fatalf("start postgres: %v", err)
	}

	url, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("postgres connection string: %v", err)
	}

	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}

	t.Cleanup(pool.Close)

	if err := database.ApplyMigrations(ctx, pool); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}

	return pool
}
```

1. `t.Helper()` first, `t.Fatalf` with context on any setup failure ([error handling in test helpers](https://google.github.io/styleguide/go/best-practices#error-handling-in-test-helpers)).
2. Cleanup is registered with `t.Cleanup`, never left to the caller.
3. The schema comes from the real migrations, never from a copy inside the test, so tests fail when a migration breaks. `sync-service` kept a hand-written schema string here, which drifts from production.

Back to [tests](../README.md#integration). Used by [tests/item](../item/README.md).
