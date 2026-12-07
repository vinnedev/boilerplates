# config/ — service environment

In `config/dotenv.go`, centralize reads through `GetEnv(key, fallback)`. An explicit process value takes precedence over the local `.env` file. In `config/env.go`, declare the options and accessors required by the service. CORS normalization, for example, belongs in `CorsAllowedOrigins()`, which turns a comma-separated list into individual origins.

| Consumer | Reference options that may apply |
| --- | --- |
| [HTTP server](../cmd/README.md) | `PORT`, `ENV_MODE`, `ALLOWED_ORIGINS`. |
| [Logger](../lib/README.md) | `LOG_LEVEL`, `SERVICE_NAME`, `APP_VERSION`, and environment. |
| [Persistence](../domain/repositories/README.md) | `DATABASE_URL` and, when a custom trust chain is required, `CA_CERT_FILE`. |
| External client | Keys, addresses, and resource names that the new project actually uses. |

At the service root, provide `.env.sample` with documented keys and local or replaceable values. Include `.env` in the Git exclusion file. Use an error that identifies the key when a required value is missing and preserve the confidentiality of its content.

**Acceptance check.** Test environment precedence, optional-value behavior, and invalid-configuration handling. The operational README must state which options each execution mode consumes.

[Operational documentation](../docs/README.md) · [Map](../README.md)
