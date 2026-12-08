# HTTP logs

The logger is configured in `lib/logger.go` on `log/slog`. Set `SERVICE_NAME` to identify the service and `APP_VERSION` to identify the build. Use `ENV_MODE` to state the environment and `LOG_LEVEL` to select the minimum level: `debug`, `info`, `warn`, or `error`.

With `ENV_MODE` set to `development`, `dev`, or `local`, output is text for the terminal. Every other value, including the default `production`, writes one JSON object per line to standard output.

| Field | Source |
| --- | --- |
| `time`, `level`, `msg` | `log/slog`. |
| `service`, `environment`, `version` | Configuration, on every record. |
| `request_id`, `correlation_id`, `method`, `path` | `middleware/logging.go`, on every record logged with the request context. |
| `status`, `response_bytes`, `duration_ms` | The `request completed` record written when the handler returns, or `request aborted` at warn level when the connection was dropped mid-response. |
| `error` | The cause of a failed request, a failed health check, or a startup error. It stays in the log and never reaches the response body. |
| `panic`, `stack` | The `panic recovered` record. |

A response with status 500 or above is logged at error level. Successful `GET` and `HEAD` requests to `/live` and `/ready` are logged at debug level, so probes stay out of the default output. Any other method or a rejected request on those paths is logged like every other route. The query string, request and response bodies, and header values other than the two identifiers are never logged.

Log with the request context, as in `slog.InfoContext(ctx, ...)`, so the record carries the identifiers. Avoid `WithGroup` on a logger used inside a request: the identifiers would be nested under the group and no longer match a search for `request_id`.

## Headers

| Header | Request | Response |
| --- | --- | --- |
| `X-Request-ID` | Optional. Reused when it has at most 128 characters from letters, digits, `-`, `_`, and `.`. Otherwise the service generates one. | Always returned. |
| `X-Correlation-ID` | Optional, same rule. Defaults to the request ID. | Always returned. |

```sh
curl -i -H 'X-Correlation-ID: demo-42' http://localhost:8080/api/v2/items/1
```

Search the log output for `demo-42` to find every record of that call. In outbound calls, forward the correlation identifier to relate the records of both services.

[Middleware](../middleware/README.md) · [Shared infrastructure](../lib/README.md) · [Documentation guide](README.md)
