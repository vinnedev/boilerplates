# Go HTTP Service Style Guide

Use this map to build an HTTP service in another directory. Each link opens the guide for its corresponding folder, and each folder holds the code that guide describes, so this directory is both the guide and a working template. The tree below shows where each file lives in the target service. The example resources are `items` and `health`: copy the folder, keep the layers your requirements call for, and replace `items` with your domain. Start with the [build guide](BUILD-GUIDE.md) or copy one of the [prompts](PROMPTS.md). Agents follow the [agent rules](AGENTS.md).

## Responsibility map

| Folder | Decision it owns |
| --- | --- |
| [cmd/](cmd/README.md) | Server startup, global middleware, version prefixes, commands, and shutdown. |
| [config/](config/README.md) | Environment, defaults, and client configuration. |
| [routes/](routes/README.md) | Which resources each version exposes. |
| [services/](services/README.md) | HTTP method and relative path, HTTP controller, and business operation grouped by resource. |
| [contracts/](contracts/README.md) | Public representation of requests, responses, states, and events. |
| [domain/entities/](domain/entities/README.md) | Persisted representation and field-to-column mapping. |
| [domain/repositories/](domain/repositories/README.md) | Interfaces, database access per resource, and container composition. |
| [lib/](lib/README.md) | Shared database access and clients, logger, route groups, container construction, and [migrations](lib/migrations/README.md). |
| [middleware/](middleware/README.md) | Cross-cutting and route-group policies. |
| [helpers/](helpers/README.md) | Reusable responses, validation, and utilities. |
| [tests/](tests/README.md) | External suites by responsibility, v1/v2 contracts, and integration. |
| [certs/](certs/README.md) · [docs/](docs/README.md) · [.github/workflows/](.github/workflows/README.md) | TLS trust when needed, service operations, and CI. |

## Expected destination tree

```text
.
├── go.mod
├── go.sum
├── README.md
├── .env.example
├── .gitignore
├── .dockerignore
├── .golangci.yml
├── Dockerfile
├── Makefile
├── docker-compose.yml
├── cmd/{main.go,migrate.go}
├── config/{dotenv.go,env.go,cors.go}
├── routes/routes.go
├── services/<resource>/
│   ├── <resource>.routes.go
│   ├── <resource>.controller.go
│   └── <resource>.service.go
├── contracts/{<contract>.go,<contract>.v2.go}
├── domain/
│   ├── entities/<resource>.entity.go
│   └── repositories/
│       ├── repositories.go
│       └── <resource>/{<resource>.interface.go,<resource>.repository.go}
├── lib/
│   ├── {logger.go,database.go,router.go,migrations.go}
│   └── migrations/<sequence>_<change>.{up,down}.sql
├── middleware/{chain.go,logging.go,recover.go,security.go,cors.go,timeout.go,bodylimit.go}
├── helpers/{utils.go,validations.go}
├── tests/
│   ├── helpers/<utility>_test.go
│   ├── services/<resource>/<resource>_test.go
│   ├── {cmd,config,lib,middleware}/<subject>_test.go
│   └── {testdatabase,testserver}/
├── docs/LOGGING.md
└── .github/{dependabot.yml,workflows/ci.yml}
```

Replace `<resource>` with the domain name and `<contract>` with the contract subject. Brace notation groups sibling files. The example describes an HTTP service with database persistence in PostgreSQL. Add certificates according to the environment. Each catalog folder contains instructions for composing this tree.

## How the code connects

**At startup**, `cmd/main.go` creates the root HTTP router with `lib.NewRouter` and mounts each version group. The template mounts `/api/v1` and `/api/v2` as sibling groups and passes both to `routes.SetupRoutes(v1, v2)`. A service with one version mounts `/api/v1` and calls `routes.SetupRoutes(v1)`. The aggregator calls each resource registrar in the groups that must expose it. The [routes guide](routes/README.md) covers identical, changed, and version-exclusive contract cases.

**When handling a request**, the `<resource>.controller.go` handler parses input, calls the operation in `<resource>.service.go`, and translates the result into the HTTP contract. When the operation uses a database, it gets the resource interface from the container returned by `lib.Repositories()`. The adapter queries the database using the received context and returns the entity or error.

**When composing persistence**, `lib/database.go` provides reader and writer connections to `repositories.New(opts Options)`. That constructor instantiates each implementation with `NewRepository(writer, reader)` and fills a typed field in `repositories.Container`. The controller and router do not know about database access. Another HTTP representation of the same resource can reuse the complete operation.

## Run the template

Go 1.27.4 and Docker are the prerequisites. `GOTOOLCHAIN=auto` fetches the Go version declared in `go.mod`.

```sh
cp .env.example .env
make up
make migrate
make run
```

| Command | What it does |
| --- | --- |
| `make up` · `make down` | Start or remove the local PostgreSQL from `docker-compose.yml`. |
| `make migrate` · `make rollback` | Apply every pending migration, or revert the latest one. Applying twice changes nothing. |
| `make run` | Start the server with `go run ./cmd serve`. |
| `make test` · `make test-all` | Unit tests without Docker, then every test including PostgreSQL and the built binary. |
| `make lint` · `make vuln` · `make check` | `golangci-lint`, `govulncheck`, and both plus `test-all`. |

The binary takes one command: `serve` (the default), `migrate`, or `rollback`. The container image runs `serve` and listens on `PORT`, 8080 by default. Run `migrate` as a release step before the new revision receives traffic.

## Routes

| Route | v1 | v2 |
| --- | --- | --- |
| `GET /` | Redirects to `/api/v1/` with 307. | |
| `GET /live` · `GET /ready` | Unversioned probes: 204 for liveness, 200 or 503 with `{"ready":true,"database":true,"draining":false}` for readiness. After `SIGTERM` readiness answers 503 with `"draining":true` for `SHUTDOWN_DELAY` before the listener closes. | |
| `GET /api/<version>/` | `{"service":"...","version":"...","api":"v1"}` | Same shape with `"api":"v2"`. |
| `GET /api/v1/health` | `{"status":"ok"}` or 503. | Not published: 404. |
| `POST /api/<version>/items` | 201, `Location`, `{"id":1,"name":"mug","created_at":"..."}` | 201, `Location`, `{"data":{...}}` |
| `GET /api/<version>/items/{id}` | `{"id":1,"name":"mug","created_at":"..."}` | `{"data":{...}}` |
| `GET /api/<version>/items?limit=20&after=1` | `{"items":[...],"next_after":2}`, `next_after` omitted on the last page. | `{"data":[...],"page":{"next_after":2}}`, `null` on the last page. |

`POST` accepts `{"name":"mug"}` with `Content-Type: application/json`. Every error uses `{"message":"...","status":400,"error":"invalid_request"}`: 400 for invalid input, 404 for a missing record or route, 405 with `Allow` for an unsupported method, 409 for a repeated name, 413 for a body above `MAX_BODY_BYTES`, 415 for another content type, 500 with no internal detail, 503 when a dependency is down, and 504 when `REQUEST_TIMEOUT` expires. [Logging and headers](docs/LOGGING.md)

The template publishes these routes without authentication. Decide who may call each operation before adding domain code and apply the policy as described in the [middleware guide](middleware/README.md).

## Writing conventions

For implementation decisions, consult the [Google best practices applied to the service](../BEST-PRACTICES.md) and [style decisions with local conventions](../STYLE-DECISIONS.md).

- Use English resource packages, `snake_case` for compound directories, and role suffixes after a dot in filenames. For example, package `purchase_orders` can contain `purchase_orders.controller.go`.
- Export values called by another package, such as `Routes`, `New`, and public operations. Prefer private `handle<Operation>` handlers and a private `repository` database implementation.
- Validate at boundaries, return early on errors, and keep the success path readable. Pass the calling context to I/O and preserve Go causes that callers need to distinguish. Use concrete types for contracts and entities with corresponding tags.
- Keep files in UTF-8 and code self-documenting, with no comments in code. Record operational decisions in Markdown and run `golangci-lint fmt ./...` on generated code.
- Add authorization policies, queues, and other adapters according to the new domain requirements. Layer guides record observed variations to inform that choice.

## Origin and decisions

The layout comes from two production HTTP services. The first used MySQL through `sqlx`, `gorilla/mux`, and `zerolog`. Its successor moved to PostgreSQL, `chi`, `log/slog`, SQL migrations, a Makefile, and middleware for idempotency, rate limiting, and timeouts. The template keeps their folder layout, file naming, and v1/v2 registration, and changes the points below. Versions were checked with `go list -m -u all` on 2026-12-07.

| Topic | References | Template | Reason |
| --- | --- | --- | --- |
| Go version | 1.24 and 1.26 | 1.27.4 | Current release. `go.mod`, the Dockerfile, and CI read the same version. |
| Router | `gorilla/mux` v1.8.1, later `chi` | `net/http` `ServeMux` behind [lib/router.go](lib/README.md) | Method and path patterns are in the standard library since Go 1.22. `gorilla/mux` has had no release since 2023-10. The small group type adds only the prefix, group policies, and JSON bodies for 404 and 405. |
| CORS | `gorilla/handlers` v1.5.2 | [middleware/cors.go](middleware/README.md) | No release since 2023-10. The replacement matches exact origins, never sends credentials, and is off when `ALLOWED_ORIGINS` is empty. An entry that is not `*` or a bare origin stops the start. The reference fell back to `*`. |
| Logger | `zerolog`, later `log/slog` | `log/slog` | Standard library. A handler adds the request identifiers to every record logged with the request context. |
| Database | MySQL, later PostgreSQL through `sqlx` over the `pgx` stdlib adapter | PostgreSQL through `pgx` v5.13.0 `pgxpool` | One maintained driver with its own pool, context cancellation, and typed errors. `sqlx` has had no release since 2024-04 and `pgx` scans rows into structs by `db` tag. |
| Reader and writer | Both options received the same handle | `DATABASE_URL` for the writer, optional `DATABASE_READER_URL` for the reader, optional `DATABASE_MIGRATION_URL` for `migrate` and `rollback` | The split in `repositories.Options` now reaches configuration. One URL serves every role, and a separate migration URL lets the serving role hold no DDL rights. |
| Database transport | `sslmode` left to the driver default | The URL must state `sslmode` | The driver default tries TLS and falls back to plaintext without a word. `disable`, `require`, `verify-ca`, and `verify-full` are accepted, and `verify-full` is the production value. A URL that cannot be parsed is reported without its text, because the driver error can carry the password. |
| Container access | Lazy `lib.UseSqlx()` that exited the process on failure | `lib.ConnectDatabase` once at startup, `lib.Repositories()` returns the container or an error | No package state changes after startup, a wrong URL fails the deploy instead of the first request, and tests install fakes with `lib.UseRepositories`. |
| Migrations | SQL files applied by the `golang-migrate` CLI | SQL files embedded in the binary, applied by `serve`'s sibling command `migrate` | No extra tool or image at deploy time. One transaction under an advisory lock makes concurrent and repeated runs safe. `rollback` runs the `down` file of the latest version. |
| `.env` loading | `godotenv` v1.5.1 in `init` | A small loader in [config/dotenv.go](config/README.md), called from `main` | No release since 2023-02 for a local-development convenience. Process values still win over the file. |
| Configuration | Package variables read at import, invalid numbers silently replaced by defaults | `config.Load()` returns a typed struct or one error listing every invalid key | A typo in a timeout or pool size stops the start. Errors name the key and never the value. `DATABASE_URL` has no default. |
| Request IDs | `google/uuid` | `crypto/rand.Text` | Standard library since Go 1.24. |
| Validation | `go-playground/validator` | Functions in [helpers/validations.go](helpers/README.md) | Four rules do not justify a reflection-based dependency. Decoding uses `encoding/json/v2` and rejects unknown, repeated, and wrong-case members, trailing data, invalid UTF-8, and other content types. |
| Error body | `{"error": "..."}` in the successor, `RestError` in the first service | `helpers.RestError` everywhere, including 404, 405, and recovered panics | One error shape. Unexpected failures are logged with the request ID and answered with a fixed message. |
| Resilience middleware | In-memory idempotency cache, per-address rate limiter | Not included | Both keep state per instance and key on values that only the deployment can define: caller identity and the trusted proxy chain. A repeated `POST /items` returns 409 through the unique constraint. See the [middleware guide](middleware/README.md) before adding either. |
| Global policies | Request ID, recoverer, and timeout from `chi` | [logging, recover, security headers, timeout, and body limit](middleware/README.md) in this repository | Same behavior without the router dependency, plus response headers for a JSON API and one body limit for every route. |
| Root redirect | 301 to `/api/v1/` | 307 | A permanent redirect stays cached in clients after the default version changes. |
| Probes | `/health`, `/livez`, `/readyz` under `/api/v1` | `/live` and `/ready` at the root, `/api/v1/health` kept | Probes do not move when a version is retired, and both boilerplates of the catalog answer the same paths. Successful probe requests are logged at debug level. The database check is shared for one second, so a burst of unauthenticated probe requests costs one connection. |
| Shutdown deadline | `-graceful-timeout` flag | `GRACEFUL_SHUTDOWN_TIMEOUT` | One configuration source. The first argument selects the command. |
| Listen address | Every interface | `HOST`, empty for every interface, `127.0.0.1` in `.env.example` | A local run does not publish an unauthenticated API to the network. A container leaves `HOST` unset. |
| Tests | `testify`, mocks, unit tests next to the code | `testing`, `go-cmp`, `testcontainers-go` v0.45.0, all under [tests/](tests/README.md) | No assertion library. Integration tests run the built binary against PostgreSQL, so they cover the prefixes mounted in `cmd/main.go`. |
| Image | `alpine` runtime, root user | Distroless static, non-root, digests pinned | Smaller attack surface. Same Dockerfile as the event worker boilerplate plus `WORKDIR /`, so the process does not look for `.env` in a directory its user can write. The PostgreSQL image of `docker-compose.yml` and of the tests is pinned by the same digest. |
| CI | Vet and test, tags for actions | Lint, `govulncheck`, tests with integration, image build, actions pinned by commit, weekly Dependabot updates | Same workflow as the event worker boilerplate. `govulncheck` is a `tool` dependency in `go.mod`, so `go tool govulncheck ./...` runs the version recorded in `go.sum`. |
| Environment template | `.env.sample` | `.env.example` | Same name as the event worker boilerplate, and one of the names the catalog scaffolder copies. |

[Implement step by step](BUILD-GUIDE.md) · [Ask an LLM to create or review](PROMPTS.md)
