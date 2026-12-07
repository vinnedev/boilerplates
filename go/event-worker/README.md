# Go event worker

A guide for building a Go microservice that receives events from a message broker, applies a domain rule and persists the result. The structure comes from `sync-service`, a LavinMQ consumer backed by PostgreSQL, generalized so that the transport is a swappable adapter. The same layout serves pull transports (AMQP with RabbitMQ or LavinMQ, Kafka, Amazon SQS, Google Pub/Sub) and push transports that call the service over HTTP (Cloudflare Queues through a Worker, Pub/Sub push), and the domain code knows none of them.

This folder contains no runnable code. The directory tree is the tree of the final service, and every directory holds a README that states what belongs there, how to write it and which other parts it talks to. Code blocks in the READMEs are shapes to follow, not files to paste without adapting.

Language-level rules come from the [Google Go Style Guide](docs/go-style/README.md). This guide adds the service-level rules on top.

## When to use

| Use this base for | Use another base for |
| --- | --- |
| Syncing state owned by another system (users, orders, catalogs) | Synchronous HTTP APIs: see the [HTTP guide](../http/README.md) |
| Projecting events into read tables | Scheduled jobs without a queue (cron) |
| Processing asynchronous commands with retry and a dead-letter destination | Stream processing with windows and aggregations (Flink, Beam) |

## Service tree

```
<service>/
├── cmd/                       bootstrap, composition and driver registry
├── config/                    typed environment reading
├── database/                  pool, migrations and idempotent write patterns
│   └── migrations/
├── services/
│   ├── broker/                transport-agnostic contract: message, delivery, worker, router, retry
│   │   ├── amqp/              RabbitMQ and LavinMQ adapter (reference)
│   │   ├── kafka/             Kafka adapter
│   │   ├── sqs/               Amazon SQS adapter
│   │   ├── pubsub/            Google Pub/Sub adapter
│   │   ├── push/              HTTP push bridge (Cloudflare Queues, Pub/Sub push)
│   │   └── memory/            in-memory adapter for tests
│   └── item/                  example domain: replace with yours
├── tests/                     external test packages per package, container helpers
├── docs/                      recipes, anti-patterns and the Go style index
├── .github/workflows/         CI and deploy
├── AGENTS.md                  rules for agents editing the service
├── Dockerfile
├── docker-compose.yml
├── Makefile
├── .env.example
├── .golangci.yml
└── go.mod
```

Only the driver the service uses goes into the final repository. The other READMEs under `services/broker/` exist here to show that switching transport touches one package and one line of the registry in `cmd/`.

## Reading order

| Step | Read | To decide |
| --- | --- | --- |
| 1 | [Principles](#principles) and [path of a message](#path-of-a-message) | What is non-negotiable |
| 2 | [services/broker](services/broker/README.md) | Message contract, worker and error classification |
| 3 | The chosen driver: [amqp](services/broker/amqp/README.md), [kafka](services/broker/kafka/README.md), [sqs](services/broker/sqs/README.md), [pubsub](services/broker/pubsub/README.md) or [push](services/broker/push/README.md) | How Ack, Retry and DeadLetter become transport operations |
| 4 | [services/item](services/item/README.md) | Shape of a domain package |
| 5 | [database](database/README.md) | Pool, migrations and idempotent writes |
| 6 | [config](config/README.md) | Environment variables and validation |
| 7 | [cmd](cmd/README.md) | Composition and shutdown order |
| 8 | [tests](tests/README.md) | What to test and against which real dependencies |
| 9 | [.github/workflows](.github/workflows/README.md) and [root files](#root-files) | Build, image and CI |
| 10 | [docs](docs/README.md) | Step-by-step recipes, anti-patterns and the [Go style index](docs/go-style/README.md) |

## Principles

1. At-least-once delivery. Every transport can redeliver a message, so every handler is idempotent. Idempotency lives in the database, not in process memory.
2. One-way dependencies. `services/<domain>` imports neither `services/broker` nor any driver. `services/broker` imports no domain. Drivers import only `services/broker` and `config`. Only `cmd` knows everything and wires it together.
3. The transport hides behind `Delivery`. The worker decides between `Ack`, `Retry(delay)` and `DeadLetter(reason)`, and each driver maps those three decisions onto its broker.
4. Errors are classified by identity with `errors.Is`, never by message text. Permanent failures go to the dead-letter destination, transient failures come back with backoff, and logical success (duplicate, stale version) is acknowledged.
5. Bounded concurrency and bounded time. A fixed number of workers, a timeout per message, a timeout to settle, and a shutdown that finishes in-flight work.
6. Configuration is read and validated at startup. An invalid value stops the process before the first message is consumed.
7. Structured JSON logs with `log/slog`, carrying `message_id`, `attempt`, `outcome` and `duration_ms`. An error is logged once, where it is handled.
8. No comments in code. Package, type and function names carry the intent, and extra context goes into these READMEs or the pull request description. This overrides the doc comment rule of the Google guide, as listed in [house rules](docs/go-style/README.md#house-rules).
9. Early returns instead of `else`, and lookup tables (`map`) instead of `switch` or `if` chains that pick a value or a handler by key.

## Dependency graph

```
cmd ──► config
cmd ──► database ──► config
cmd ──► services/broker ──► config
cmd ──► services/broker/<driver> ──► services/broker, config
cmd ──► services/<domain> ──► pgx
```

An import outside this graph means the responsibility sits in the wrong package.

## Path of a message

| Step | Where | What happens |
| --- | --- | --- |
| 1 | [Driver](services/broker/README.md#subscriber) | Receives from the broker, converts to `broker.Message` and sends a `Delivery` to the worker channel. |
| 2 | [Worker](services/broker/README.md#worker) | One of N workers takes the delivery and calls the handler with a timeout and panic recovery. |
| 3 | [Router](services/broker/README.md#router-and-envelope) | Decodes the envelope `{"id","type","occurred_at","data"}` and picks the route by `type` from a `map`. |
| 4 | [Domain: message.go](services/item/README.md#messagego) | Decodes `data` into the DTO, validates it and converts it to the entity. |
| 5 | [Domain: service.go](services/item/README.md#servicego) | Runs the use case and turns logical success (duplicate or stale record) into `nil`. |
| 6 | [Domain: repository.go](services/item/README.md#repositorygo) | Writes with parameterized, idempotent SQL. |
| 7 | [Worker: settle](services/broker/README.md#settle-decision) | Classifies the result and calls `Ack`, `Retry` or `DeadLetter`. |
| 8 | Driver | Maps the decision onto the broker, confirming the destination before releasing the original. |

## Root files

| File | Expected content |
| --- | --- |
| `go.mod` | Module `github.com/<org>/<service>`, Go version equal to the build image. Minimal direct dependencies: `pgx/v5`, `golang.org/x/sync`, the chosen driver SDK, `godotenv`, `testcontainers-go` and `go-cmp`. |
| `Dockerfile` | Multi-stage build, static binary, minimal final image, non-root user. `EXPOSE` only the [HTTP server](cmd/README.md#http-server) port. |
| `docker-compose.yml` | Local broker and database with healthchecks, the first migration mounted into the database, the service depending on both being healthy. Ports published on `127.0.0.1` only. |
| `Makefile` | Targets `build`, `run`, `test` (short, with `-race`), `test-integration`, `lint`, `vet`, `vuln`, `up`, `down`. |
| `.env.example` | Every variable from [config](config/README.md#variables) with local development values. `.env` is in `.gitignore`. |
| `.golangci.yml` | Linters `wsl_v5`, `nlreturn`, `whitespace`, `errorlint`, `bodyclose`, `noctx`, `unconvert`, `gosec` and `govet` with `shadow` enabled, plus the standard set. Lint must end with `0 issues`. |
| `AGENTS.md` | The rules from this base's [AGENTS.md](AGENTS.md), adapted to the service name. |

```dockerfile
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/worker ./cmd

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/worker /worker
ENTRYPOINT ["/worker"]
```

## Using it with an LLM

Hand over this whole folder and adapt the request below.

> Read `README.md`, `AGENTS.md` and the READMEs in the reading order. Build the Go service **[name]** that consumes **[events]** over **[amqp | kafka | sqs | pubsub | push]** and writes to **[database]**. Follow exactly the folder tree, file names, dependency graph and contracts described. For each message type, follow `docs/new-message-type.md`. Apply `docs/go-style/` for language-level decisions. Do not write comments in code. When done, run `gofmt`, `go vet`, `golangci-lint run` and the tests with `-race`, and list which file implements each step of the path of a message.

## Origin

These decisions come from a full read of `sync-service` at commit `2b35db8` on `dev`. What it did well became a rule, and what carried risk became an [anti-pattern](docs/anti-patterns.md).

| In sync-service | In this base |
| --- | --- |
| `services/lavinmq/` coupled to AMQP | Agnostic `services/broker/` with drivers as subpackages |
| `map[MessageType]handlerFunc` in `cmd/main.go` | `broker.Router` with a `map[string]Route` built in `cmd` |
| `.retry` queue with per-message TTL and a `.dlq` queue | Kept in the AMQP driver, generalized as `Delivery.Retry` and `Delivery.DeadLetter` |
| Error classification by substring | Sentinels with `errors.Is` and a `Classifier` per domain |
| `entity.go`, `errors.go`, `message.go`, `repository.go`, `service.go` per domain | Kept unchanged |
| Tests in `tests/<package>/` with Testcontainers | Kept, plus a contract suite shared by every driver |
| An identical `logger.go` in every package | One `*slog.Logger` injected by `cmd` |
| `cloudflare` transport: a Worker consumes Cloudflare Queues and posts to `/internal/sync/events`, status code decides ack, retry or dead-letter | The [push driver](services/broker/push/README.md), feeding the same worker as every pull driver |
| `if config.SYNC_TRANSPORT == "cloudflare"` checks spread over `cmd/main.go` | One driver registry lookup in [cmd/drivers.go](cmd/README.md#driversgo) |
| Passive queue declaration as a startup preflight | Kept as the default [topology mode](services/broker/amqp/README.md#topology-ownership) of the AMQP driver |
| `/ready` with database and broker status, and a standby mode that stays connected without consuming | The [HTTP server](cmd/README.md#http-server) and `WORKER_ENABLED` |
| Allowlisted, public-IP-only HTTPS downloads for URLs received in messages | The [URLs from messages](services/README.md#urls-from-messages) rule |
