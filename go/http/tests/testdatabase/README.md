# tests/testdatabase/

Helper package that starts PostgreSQL with `testcontainers-go`. It is the only place where tests create a database.

| Function | Use |
| --- | --- |
| `Start(t)` | Starts a container, applies `lib.ApplyMigrations`, and returns the connection URL. |
| `StartEmpty(t)` | Returns the URL of a database with no schema, for migration tests. |
| `Connect(t, url)` | Opens a pool with `lib.OpenPool` and closes it when the test ends. |
| `Config(url)` | Returns a `config.Database` with small limits for tests. |

Every function calls `t.Helper()` and stops the test with context when setup fails. `StartEmpty` skips the test under `go test -short`, so unit runs need no Docker. The schema comes from the real migrations, never from a copy inside a test, so a broken migration fails the suite. The image reference, tag and digest, is the one in `docker-compose.yml`. Change both together.

[Test suite](../README.md) · [Migrations](../../lib/migrations/README.md)
