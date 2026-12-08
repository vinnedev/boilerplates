# database

Creates the PostgreSQL connection pool and holds the service migrations. It contains no domain queries: each domain writes its own in its `repository.go`, receiving the `*pgxpool.Pool` through its constructor.

| File | Responsibility |
| --- | --- |
| `config.go` | `Config`, `DefaultConfig()` and `Validate()` with sentinels (`ErrMissingURL`, `ErrMalformedURL`, `ErrImplicitTransport`, `ErrInvalidPoolBounds`, `ErrInvalidConnTimeout`). |
| `service.go` | `Connect(ctx, Config) (*pgxpool.Pool, error)`: validates, applies pool limits, sets `application_name` and pings with a timeout. |
| `migrations.go` | `//go:embed migrations/*.sql` and `ApplyMigrations(ctx, pool)`, which applies the pending `.up.sql` files and records them in `schema_migrations`. Run by `./app migrate` and by the integration tests. |
| `migrations/` | Pairs of `NNNN_<description>.up.sql` and `.down.sql`. |

Back to the [base README](../README.md). Used by [cmd](../cmd/README.md) and by the [domain](../services/item/README.md#repositorygo) repositories. Variables are listed in [config](../config/README.md#variables).

## config.go

pgx pool limits are `int32`. `DefaultConfig` rejects values outside 0 to 32768 before converting, and `Validate` requires `MaxConnections >= 1`, `0 <= MinConnections <= MaxConnections` and a positive `ConnectTimeout`. `MaxConnections` must exceed `WORKER_CONCURRENCY`, otherwise workers wait for a connection and the handler timeout expires for nothing.

`Validate` also checks the URL itself. It must parse with `url.Parse` (`ErrMalformedURL`) and its query must set `sslmode` to one of four values (`ErrImplicitTransport`). Neither error echoes the URL, which carries the password.

```go
var transportModes = map[string]struct{}{
	"disable":     {},
	"require":     {},
	"verify-ca":   {},
	"verify-full": {},
}
```

```go
parsed, err := url.Parse(c.URL)
if err != nil {
	return ErrMalformedURL
}

if _, explicit := transportModes[parsed.Query().Get("sslmode")]; !explicit {
	return ErrImplicitTransport
}
```

Without `sslmode`, pgx uses `prefer`: it tries TLS and silently falls back to clear text, so a misconfigured server downgrades the connection with no error. Requiring the mode makes the choice visible in the configuration. `.env.example` uses `sslmode=disable` for the local compose, and production should use `verify-full`, as described in [transport security](../config/README.md#transport-security). The check reads the URL query, so `DATABASE_URL` must be in URL form (`postgres://...`), not the keyword form (`host=... sslmode=...`).

## service.go

```go
func Connect(ctx context.Context, cfg Config) (*pgxpool.Pool, error) {
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("database config: %w", err)
	}

	poolConfig, err := pgxpool.ParseConfig(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}

	poolConfig.MaxConns = cfg.MaxConnections
	poolConfig.MinConns = cfg.MinConnections
	poolConfig.ConnConfig.ConnectTimeout = cfg.ConnectTimeout
	poolConfig.ConnConfig.RuntimeParams["application_name"] = cfg.ApplicationName

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("create database pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, cfg.ConnectTimeout)
	defer cancel()

	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()

		return nil, fmt.Errorf("ping database: %w", err)
	}

	return pool, nil
}
```

Managed authentication (RDS IAM, Cloud SQL connector) goes here as `poolConfig.BeforeConnect` or a custom dialer, switched on by a flag in `Config`. `sync-service` does this with `feature/rds/auth` when `DATABASE_IAM_AUTH=true`.

## Migrations

`ApplyMigrations` runs everything in one transaction:

```go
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
```

1. `pg_advisory_xact_lock` serializes concurrent runs. The lock is released when the transaction ends, so a crashed run never leaves it held.
2. `schema_migrations(version TEXT PRIMARY KEY, applied_at TIMESTAMPTZ)` records each applied version, the file name without `.up.sql`. `applyMigration` inserts the version with `ON CONFLICT (version) DO NOTHING` and executes the file only when the insert added a row.
3. Pending files run in name order inside the same transaction. Any failure rolls back every pending file and its version rows.

The result is safe to run twice and from several replicas at once: the second run finds every version recorded and changes nothing. `tests/database` checks this with four parallel runs followed by a fifth.

A consequence of the single transaction: statements that PostgreSQL refuses inside a transaction block, such as `CREATE INDEX CONCURRENTLY`, `DROP INDEX CONCURRENTLY` or `VACUUM`, cannot be migrations here. Run them with their own tooling as a separate deploy step. `ApplyMigrations` never runs `.down.sql` files: they document how to revert by hand.

The first pair creates the table of the example domain:

```sql
CREATE TABLE IF NOT EXISTS items (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    price_cents BIGINT NOT NULL CHECK (price_cents >= 0),
    updated_at TIMESTAMPTZ NOT NULL
);
```

```sql
DROP TABLE IF EXISTS items;
```

Rules:

1. Four-digit sequence number and a `snake_case` description. Never edit or rename an applied migration: its version is recorded, so the change would never run. Add the next one.
2. Migrations run as a separate step of the deploy with `./app migrate` (`make migrate` locally), not at the startup of every worker replica. The `worker` command never applies them.
3. Every `.up.sql` has a `.down.sql` that reverts it.
4. If the database belongs to another service, this folder does not exist: the worker writes only to what the owner exposes, and the schema used in tests comes from the owner's repository. One database per service is the default.

## Idempotent writes

The broker can deliver the same message more than once and out of order. Pick one of the patterns below for each message type and record the choice in the domain README.

| Pattern | When | How the duplicate shows up |
| --- | --- | --- |
| Upsert with a version guard | Full aggregate state with `updated_at` or `version` | `RowsAffected() == 0` becomes `ErrStale<Entity>`, which the service treats as success |
| Insert with a natural key | One-time creation, never updated | `ON CONFLICT DO NOTHING` with `RowsAffected() == 0` becomes `Err<Entity>AlreadyExists`, treated as success |
| Inbox | Effects that are not an upsert (increments, external calls) | Table `processed_messages(message_id PRIMARY KEY)` written in the same transaction as the effect |

Upsert with a version guard, the pattern of the example domain:

```sql
INSERT INTO items (id, name, price_cents, updated_at)
VALUES ($1, $2, $3, $4)
ON CONFLICT (id) DO UPDATE
SET name = EXCLUDED.name,
    price_cents = EXCLUDED.price_cents,
    updated_at = EXCLUDED.updated_at
WHERE items.updated_at < EXCLUDED.updated_at
```

The guard trusts the timestamp in the message. A record with a far-future `updated_at` would win every later comparison and freeze the row, which is why the [item message](../services/item/README.md#messagego) rejects `updated_at` more than five minutes ahead. When the source system owns a monotonic `version` per aggregate, guard on it instead: it does not depend on clocks and cannot be pushed ahead by a skewed or forged wall-clock value.

Inbox in the same transaction, for a domain that needs it. The template has no inbox table, so this is the shape to build:

1. Add a migration with `processed_messages(message_id TEXT PRIMARY KEY)`.
2. In the repository, open a transaction with `pgx.BeginFunc`, as `ApplyMigrations` does.
3. Insert the message identifier with `INSERT INTO processed_messages (message_id) VALUES ($1) ON CONFLICT DO NOTHING`. When `RowsAffected() == 0`, return `ErrAlreadyProcessed`, which the service treats as success.
4. Apply the effect in the same transaction, so the identifier and the effect commit or roll back together.

The identifier is the `id` field of the [envelope](../services/broker/README.md#router-and-envelope), which is stable across redeliveries on every transport. The route receives it through `broker.EnvelopeRoute`.

## Publishing events from the worker

When a use case must emit an event after writing, do not publish to the broker inside the handler: the write may commit and the publish may fail. Write the event to an `outbox` table in the same transaction and publish from it with a `broker.Publisher` in a separate loop owned by `cmd`, marking each row as sent only after the broker confirms.
