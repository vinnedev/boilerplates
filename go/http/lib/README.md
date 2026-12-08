# lib/ — shared infrastructure

The `lib` package provides infrastructure used by multiple resources. [Services](../services/README.md) obtain shared dependencies through this package. Each resource keeps its queries and rules in its own package.

| Destination file | Responsibility |
| --- | --- |
| `logger.go` | `InitializeLogger(configuration)` configures the `log/slog` default logger with level, service, environment, and version. `WithRequestContext(ctx, attributes...)` stores identifiers and HTTP context in the request context, and the handler adds them to every record logged with that context. Output is text when `ENV_MODE` is `development`, `dev`, or `local`, and JSON otherwise. |
| `database.go` | `ConnectDatabase(ctx, configuration)` opens the bounded `pgxpool` pools once at startup and `Repositories() (*repositories.Container, error)` retrieves the shared container. Pass handles through `repositories.Options{Writer, Reader}`. The same connection source can serve both roles: the reader is a second pool only when `DATABASE_READER_URL` is set. `CloseDatabase()` releases the pools at shutdown, `OpenPool` serves one-off commands and refuses a URL that cannot be parsed or that leaves `sslmode` to the driver default, without repeating the URL in the error, and `UseRepositories(container)` installs fakes in tests. |
| `router.go` | `NewRouter(notFound, methodNotAllowed)` wraps one `http.ServeMux`. `Group(prefix, policies...)` returns a route group that shares the mux, and `HandleFunc(method, path, handler)` registers the pattern under the group prefix behind the group policies. Unmatched requests reach the two handlers given to `NewRouter`, with `Allow` preserved on 405. |
| `migrations.go` | `ApplyMigrations(ctx, pool)` and `RevertMigration(ctx, pool)` run the SQL files embedded from [migrations/](migrations/README.md). |
| Specific client file | Place initialization for a dependency shared by multiple resources here only when the HTTP service consumes it. |

The source design protects shared initialization and returns a repository container. The template initializes it once in `cmd/main.go` and keeps it in an atomic pointer, so nothing in the package changes after startup. `Repositories()` returns `ErrDatabaseNotConnected` before that, and the service propagates the error. A transient connection failure surfaces as a query error and the pool reconnects on the next call. This preserves the boundary between connection access and query implementation.

Define connection limits and timeouts and read optional TLS settings from the [environment](../config/README.md). `pgx` reads `sslmode` and `sslrootcert` from the connection URL. If a custom CA is needed, follow the [certificate guide](../certs/README.md). Build the container with `repositories.New(opts)`. Inside that constructor, call each resource package’s `NewRepository(writer, reader)`. [Repository guide](../domain/repositories/README.md)

[Request middleware](../middleware/README.md) · [Map](../README.md)
