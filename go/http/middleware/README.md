# middleware/ — request policy

A simple middleware follows the `func(http.Handler) http.Handler` signature. When configuration is required, a composition function accepts the policy and returns the middleware. Register global components in the [bootstrap](../cmd/README.md) and resource-specific components in the [resource](../services/README.md) version route group.

| Destination file | When to create it and how to apply it |
| --- | --- |
| `chain.go` | `Chain(handler, policies...)` applies the policies so that the first one listed runs first. |
| `logging.go` | The reference applies `LoggingMiddleware` to the root HTTP handler. Reuse or generate `X-Request-ID`, derive correlation when absent, and log method, path, status, duration, and response size through the [shared logger](../lib/README.md). A received identifier is reused only when it has at most 128 characters from letters, digits, `-`, `_`, and `.`. The query string, headers, and bodies are never logged. |
| `recover.go` | `Recover` turns a panic into a 500 with the standard error body, logs the value and stack with the request ID, and aborts the connection when the response had already started. |
| `security.go` | `SecurityHeaders` sets `Cache-Control: no-store`, `Content-Security-Policy`, `Referrer-Policy`, `X-Content-Type-Options`, and `X-Frame-Options` on every response. A handler that serves cacheable data overrides `Cache-Control`. |
| `cors.go` | `CORS(origins)` answers preflight requests and allows exact origins from `ALLOWED_ORIGINS`. It never allows credentials, and with an empty list it adds nothing. |
| `timeout.go` | `Timeout(limit)` puts the `REQUEST_TIMEOUT` deadline on the request context. Controllers answer 504 when it expires. |
| `bodylimit.go` | `BodyLimit(maxBytes)` rejects a declared length above `MAX_BODY_BYTES` with 413 and caps streamed bodies. |
| `auth.go` | When the resource is protected, validate identity, place authorized data in context, and enforce the required permission. Rules for who may call the operation belong to the target domain. |
| `idempotency.go` | For operations that may be repeated, define key scope, retention period, and storage appropriate for the number of instances. The template does not ship it: with more than one instance the keys belong in the database, scoped by the authenticated caller. |
| `resilience.go` | When a dependency requires transient-failure handling, centralize retry and circuit-breaker policy and honor the request deadline. |

In the reference protected group, the order is authentication → idempotency → resilience → handler. This lets a repeated-request decision use the scope of an already validated identity. For operations with external effects, repeat only work whose contract allows repetition.

The template also leaves rate limiting to the gateway. An in-process limiter counts per instance and needs the trusted proxy chain to identify the caller.

**Acceptance check.** Test an authorized call and a rejected one, and the ability to relate a request to its log through correlation. `tests/middleware/` covers the shipped policies. Document the headers the new service actually accepts and returns.

[Version composition](../routes/README.md) · [Logging documentation](../docs/README.md) · [Map](../README.md)
