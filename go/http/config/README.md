# config/ — service environment

In `config/dotenv.go`, centralize reads through `GetEnv(key, fallback)`. `LoadDotenv(path)` is called once from `main` and reads `KEY=VALUE` lines, with an optional `export` prefix, matching quotes, and `#` comments. It has no multi-line values or variable expansion. Quote a value that contains ` #`, such as a password, or the rest of the line is read as a comment. An explicit process value takes precedence over the local `.env` file, and a missing file is not an error. In `config/env.go`, declare the options required by the service in the `Config` struct and read them in `Load()`, which validates ranges and returns one error listing every invalid key. CORS normalization belongs in `CorsAllowedOrigins()` in `config/cors.go`, which turns a comma-separated list into individual origins.

| Consumer | Reference options that may apply |
| --- | --- |
| [HTTP server](../cmd/README.md) | `HOST`, `PORT`, `ENV_MODE`, `ALLOWED_ORIGINS`, `REQUEST_TIMEOUT`, `SHUTDOWN_DELAY`, `GRACEFUL_SHUTDOWN_TIMEOUT`, `MAX_BODY_BYTES`. `GRACEFUL_SHUTDOWN_TIMEOUT` must not be shorter than `REQUEST_TIMEOUT`, so a deploy never cuts a request that is still inside its deadline. |
| [Logger](../lib/README.md) | `LOG_LEVEL`, `SERVICE_NAME`, `APP_VERSION`, and environment. |
| [Persistence](../domain/repositories/README.md) | `DATABASE_URL`, optional `DATABASE_READER_URL`, optional `DATABASE_MIGRATION_URL` for a role with DDL rights, `DATABASE_MAX_CONNS`, `DATABASE_MIN_CONNS`, `DATABASE_CONNECT_TIMEOUT`, `DATABASE_MAX_CONN_LIFETIME`, `DATABASE_MAX_CONN_IDLE_TIME`. Every URL must state `sslmode`: `verify-full` in production, with `sslrootcert` when a custom trust chain is required, and `disable` only for a local database or a sidecar proxy. |
| External client | Keys, addresses, and resource names that the new project actually uses. |

At the service root, provide `.env.example` with documented keys and local or replaceable values. Include `.env` in the Git exclusion file. Use an error that identifies the key when a required value is missing and preserve the confidentiality of its content: errors wrap `ErrRequired` or `ErrInvalid` and state the accepted range, never the configured value. `DATABASE_URL` has no default. `ENV_MODE` defaults to `production`, which selects JSON logs, and an empty `ALLOWED_ORIGINS` allows no cross-origin caller. No setting falls back silently: an unknown `LOG_LEVEL`, a number or duration outside its range, or an `ALLOWED_ORIGINS` entry that is not `*` or an origin such as `https://app.example.com` stops every command before it connects to anything.

**Acceptance check.** Test environment precedence, optional-value behavior, and invalid-configuration handling, as `tests/config/` does. The operational README must state which options each execution mode consumes.

[Operational documentation](../docs/README.md) · [Map](../README.md)
