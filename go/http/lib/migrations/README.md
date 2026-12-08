# lib/migrations/ — schema changes

Each schema change is a pair of SQL files: `<sequence>_<change>.up.sql` applies it and `<sequence>_<change>.down.sql` reverts it. The sequence is a zero-padded number, such as `0002_add_item_price`, so that files sort in the order they must run. [lib/migrations.go](../README.md) embeds the files in the binary.

| Command | Behavior |
| --- | --- |
| `go run ./cmd migrate` | Applies every `up` file not yet recorded in `schema_migrations`, in order. |
| `go run ./cmd rollback` | Runs the `down` file of the latest recorded version and removes its record. |

All pending files run in one transaction that first takes an advisory lock, so a failure applies nothing, two instances started together do not collide, and running `migrate` again changes nothing. A statement that waits more than 15 seconds for a table lock fails the run instead of queueing every request behind it. A statement that cannot run inside a transaction, such as `CREATE INDEX CONCURRENTLY`, needs its own release step outside this runner.

`migrate` and `rollback` connect with `DATABASE_MIGRATION_URL` when it is set and with `DATABASE_URL` otherwise. Give the serving role only the data privileges it needs and keep schema ownership in the migration role.

Write each file so that it can be reviewed alone. Use `IF NOT EXISTS` and `IF EXISTS` where PostgreSQL supports them, name every constraint, and keep the `down` file the exact inverse of the `up` file. Never edit a file that has already been applied in an environment: add a new pair. A change that drops or rewrites data needs a compatible sequence across releases, with the code that stops using the column shipped first.

**Acceptance check.** `tests/lib/migrations_test.go` applies the files to an empty PostgreSQL, applies them again and from concurrent runners, compares the schema and the stored rows, reverts, and applies once more.

[Shared infrastructure](../README.md) · [Repositories](../../domain/repositories/README.md) · [Entry point](../../cmd/README.md) · [Map](../../README.md)
