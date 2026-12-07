# lib/ — shared infrastructure

The `lib` package provides infrastructure used by multiple resources. [Services](../services/README.md) obtain shared dependencies through this package. Each resource keeps its queries and rules in its own package.

| Destination file | Responsibility |
| --- | --- |
| `logger.go` | `InitializeLogger()` configures the structured logger with level, service, environment, and version. `WithRequestContext(...)` adds identifiers and HTTP context. Choose human-readable output for local development and structured output for production. |
| `database.go` | `Repositories() (*repositories.Container, error)` creates or retrieves shared SQL access. Initialize and reuse bounded connections. Pass handles through `repositories.Options{Writer, Reader}`. The same connection source can serve both roles. |
| Specific client file | Place initialization for a dependency shared by multiple resources here only when the HTTP service consumes it. |

The source design protects shared initialization and returns a repository container. For a new HTTP service that must respond to configuration or connection failures during a call, propagate the error to the service and allow another attempt after a transient failure. This preserves the boundary between connection access and query implementation.

Define connection limits and timeouts and read optional TLS settings from the [environment](../config/README.md). If a custom CA is needed, follow the [certificate guide](../certs/README.md). Build the container with `repositories.New(opts)`. Inside that constructor, call each resource package’s `NewRepository(writer, reader)`. [Repository guide](../domain/repositories/README.md)

[Request middleware](../middleware/README.md) · [Map](../README.md)
