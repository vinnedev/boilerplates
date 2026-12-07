# middleware/ — request policy

A simple middleware follows the `func(http.Handler) http.Handler` signature. When configuration is required, a composition function accepts the policy and returns the middleware. Register global components in the [bootstrap](../cmd/README.md) and resource-specific components in the [resource](../services/README.md) version route group.

| Destination file | When to create it and how to apply it |
| --- | --- |
| `logging.go` | The reference applies `LoggingMiddleware` to the root HTTP handler. Reuse or generate `X-Request-ID`, derive correlation when absent, and log method, path, status, duration, and response size through the [shared logger](../lib/README.md). |
| `auth.go` | When the resource is protected, validate identity, place authorized data in context, and enforce the required permission. Rules for who may call the operation belong to the target domain. |
| `idempotency.go` | For operations that may be repeated, define key scope, retention period, and storage appropriate for the number of instances. |
| `resilience.go` | When a dependency requires transient-failure handling, centralize retry and circuit-breaker policy and honor the request deadline. |

In the reference protected group, the order is authentication → idempotency → resilience → handler. This lets a repeated-request decision use the scope of an already validated identity. For operations with external effects, repeat only work whose contract allows repetition.

**Acceptance check.** Test an authorized call and a rejected one, and the ability to relate a request to its log through correlation. Document the headers the new service actually accepts and returns.

[Version composition](../routes/README.md) · [Logging documentation](../docs/README.md) · [Map](../README.md)
