# tests/testdatabase

Helper package that starts PostgreSQL with `testcontainers-go` and returns a `*pgxpool.Pool`. It is the only place where tests create a database.

| Function | Use |
| --- | --- |
| `Start(t)` | Database with `database.ApplyMigrations` already applied. What domain tests use. |
| `StartEmpty(t)` | Database without the schema, for tests of the migrations themselves. |

```go
func StartEmpty(t *testing.T) *pgxpool.Pool {
	t.Helper()

	if testing.Short() {
		t.Skip("integration test: needs Docker")
	}

	ctx := t.Context()

	container, err := postgres.Run(ctx, image,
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

	return pool
}
```

1. `t.Helper()` first, `t.Fatalf` with context on any setup failure ([error handling in test helpers](https://google.github.io/styleguide/go/best-practices#error-handling-in-test-helpers)).
2. Cleanup is registered with `t.Cleanup`, never left to the caller. `CleanupContainer` is called before the error check, so a container that started and then failed is still removed.
3. The schema comes from the real migrations, never from a copy inside the test, so tests fail when a migration breaks. `sync-service` kept a hand-written schema string here, which drifts from production.
4. The image is a constant in this package, pinned by tag and digest, and matches `docker-compose.yml` exactly:

```go
const image = "postgres:18-alpine@sha256:0115267ab5a509022df9319c77be365cef335adb71556c75f60f5360ee247e71"
```

Dependabot updates the compose file but not this constant, so change both in the same commit.
5. The connection string sets `sslmode=disable` explicitly, the same rule [database `Validate`](../../database/README.md#configgo) enforces for `DATABASE_URL`.

Back to [tests](../README.md#integration). Used by [tests/item](../item/README.md) and `tests/database`.
