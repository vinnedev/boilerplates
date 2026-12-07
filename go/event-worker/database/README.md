# database

Creates the PostgreSQL connection pool and holds the service migrations. It contains no domain queries: each domain writes its own in its `repository.go`, receiving the `*pgxpool.Pool` through its constructor.

| File | Responsibility |
| --- | --- |
| `config.go` | `Config`, `DefaultConfig()` and `Validate()` with sentinels (`ErrMissingURL`, `ErrInvalidPoolBounds`). |
| `service.go` | `Connect(ctx, Config) (*pgxpool.Pool, error)`: validates, applies pool limits, sets `application_name` and pings with a timeout. |
| `migrations.go` | `//go:embed migrations/*.sql` and `ApplyMigrations(ctx, pool)`, used by integration tests and by the migration job. |
| `migrations/` | Pairs of `NNNN_<description>.up.sql` and `.down.sql`. Every migration is reversible. |

Back to the [base README](../README.md). Used by [cmd](../cmd/README.md) and by the [domain](../services/item/README.md#repositorygo) repositories. Variables are listed in [config](../config/README.md#variables).

## config.go

pgx pool limits are `int32`. Convert after checking the range, and validate `MinConnections <= MaxConnections`. `MaxConnections` must exceed `WORKER_CONCURRENCY`, otherwise workers wait for a connection and the handler timeout expires for nothing.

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

1. Four-digit sequence number and a `snake_case` description. Never edit an applied migration, add the next one.
2. Migrations run as a separate step of the deploy (a job or a CI stage), not at the startup of every worker replica.
3. If the database belongs to another service, this folder does not exist: the worker writes only to what the owner exposes, and the schema used in tests comes from the owner's repository. One database per service is the default.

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

Inbox in the same transaction:

```go
func (r *PostgresRepository) Apply(ctx context.Context, messageID string, change Change) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, insertProcessedMessage, messageID)
		if err != nil {
			return fmt.Errorf("register message %s: %w", messageID, err)
		}

		if tag.RowsAffected() == 0 {
			return ErrAlreadyProcessed
		}

		if _, err := tx.Exec(ctx, applyChange, change.AccountID, change.Amount); err != nil {
			return fmt.Errorf("apply change: %w", err)
		}

		return nil
	})
}
```

`insertProcessedMessage` is `INSERT INTO processed_messages (message_id) VALUES ($1) ON CONFLICT DO NOTHING`. The identifier is the `id` field of the [envelope](../services/broker/README.md#router-and-envelope), which is stable across redeliveries on every transport.

## Publishing events from the worker

When a use case must emit an event after writing, do not publish to the broker inside the handler: the write may commit and the publish may fail. Write the event to an `outbox` table in the same transaction and publish from it with a `broker.Publisher` in a separate loop owned by `cmd`, marking each row as sent only after the broker confirms.
