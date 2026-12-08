# Go event worker

A guide for building a Go microservice that receives events from a message broker, applies a domain rule and persists the result. The structure comes from `sync-service`, a LavinMQ consumer backed by PostgreSQL, generalized so that the transport is a swappable adapter. The same layout serves pull transports (AMQP with RabbitMQ or LavinMQ, Kafka, Amazon SQS, Google Pub/Sub) and push transports that call the service over HTTP through a bridge (such as a Cloudflare Queues consumer Worker), and the domain code knows none of them.

This folder is both the guide and a runnable template. Every directory holds a README that states what belongs there, how to write it and which other parts it talks to, next to the working, tested code it describes. The code is the source of truth: a snippet that shows an existing file is copied from it, and the recipes describe code still to be written. A new service is created from this folder with the catalog script, as described in [creating a service](#creating-a-service).

Language-level rules come from the [Google Go Style Guide](docs/go-style/README.md). This guide adds the service-level rules on top.

## When to use

| Use this base for | Use another base for |
| --- | --- |
| Syncing state owned by another system (users, orders, catalogs) | Synchronous HTTP APIs: see the [HTTP guide](../http/README.md) |
| Projecting events into read tables | Scheduled jobs without a queue (cron) |
| Processing asynchronous commands with retry and a dead-letter destination | Stream processing with windows and aggregations (Flink, Beam) |

## Creating a service

Run the catalog script from the catalog root, two levels above this folder:

```sh
python3 scripts/catalog.py new go/event-worker <destination> \
  --set module=github.com/acme/billing-worker \
  --set service=billing-worker \
  --option transports=amqp,push
```

The script reads [boilerplate.json](boilerplate.json) and then:

1. Copies the tree to `<destination>`, leaving out `boilerplate.json`.
2. Removes every driver that was not selected in `transports`: its package, its tests, its `cmd/driver_<name>.go`, its `docker-compose.<name>.yml`, its line in the registry in `cmd/drivers.go` and its variables in `.env.example`.
3. Rewrites the module path `github.com/vinnedev/boilerplates/go/event-worker` to the `module` input everywhere, sets `BROKER_DRIVER` in `.env.example` to the first selected transport, and replaces `event-worker` with the `service` input in `.env.example`, `config/`, `cmd/`, `database/` and the driver configs.
4. Runs `go mod tidy`, `go build ./...` and `go test -short ./...` in the new project. `--skip-after` skips this step.

The transport choices are `amqp`, `kafka`, `pubsub`, `push` and `sqs`, and every one of them has a driver with code and tests. `python3 scripts/catalog.py show go/event-worker` lists the inputs and the choices. Then copy `.env.example` to `.env`, run `make up` and `make migrate`, and start the worker with `make run`. The push driver also needs `PUSH_BEARER_TOKEN`, which has no value in `.env.example`. The SQS driver needs any non-empty `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY` against the local emulator, as its [local development](services/broker/sqs/README.md#local-development) section explains.

The READMEs are copied as they are, so links in them to a driver that was not selected, such as the transport semantics map in `services/broker` pointing at `kafka/README.md`, do not resolve in the created project: those folders are removed.

## Service tree

```
<service>/
├── cmd/                         process entry point
│   ├── main.go                  command table: worker and migrate
│   ├── settings.go              process settings
│   ├── logger.go                the only slog logger
│   ├── worker.go                composition of the worker command
│   ├── migrate.go               migrate command
│   ├── drivers.go               driver registry selected by BROKER_DRIVER
│   ├── driver_amqp.go           one constructor per driver
│   ├── driver_kafka.go
│   ├── driver_pubsub.go
│   ├── driver_push.go
│   ├── driver_sqs.go
│   ├── http.go                  liveness, readiness and the push route
│   └── http_test.go             in-package tests of cmd
├── config/                      typed environment reading and .env loading
├── database/                    pool, configuration and the migration runner
│   └── migrations/              embedded SQL migrations
├── services/
│   ├── broker/                  transport-agnostic contract: message, delivery, worker, router, retry
│   │   ├── amqp/                RabbitMQ and LavinMQ driver
│   │   ├── kafka/               Kafka driver (Apache Kafka, Redpanda, MSK, Confluent Cloud)
│   │   ├── pubsub/              Google Cloud Pub/Sub streaming pull driver
│   │   ├── push/                HTTP push driver (bridge such as a Cloudflare Queues consumer Worker)
│   │   ├── sqs/                 Amazon SQS driver, standard and FIFO
│   │   └── memory/              in-memory driver for tests
│   └── item/                    example domain: replace with yours
├── tests/
│   ├── broker/                  worker, router, retry and worker config
│   ├── item/                    example domain, unit and PostgreSQL
│   ├── amqp/                    AMQP driver against a real broker
│   ├── kafka/                   Kafka driver against a real broker
│   ├── pubsub/                  Pub/Sub driver against the emulator
│   ├── push/                    push driver over HTTP
│   ├── sqs/                     SQS driver against ElasticMQ
│   ├── memory/                  memory driver against the contract suite
│   ├── database/                database config and migrations
│   ├── config/                  environment readers
│   ├── testbroker/              contract suite shared by every driver
│   └── testdatabase/            PostgreSQL container helper
├── docs/                        recipes, anti-patterns and the Go style index
├── .github/
│   ├── workflows/ci.yml         lint, vulnerabilities, tests and image build
│   └── dependabot.yml           weekly updates of modules, images, compose files and actions
├── AGENTS.md                    rules for agents editing the service
├── Dockerfile
├── docker-compose.yml           PostgreSQL for local development
├── docker-compose.<driver>.yml  one file per driver that needs a local broker: amqp, kafka, pubsub, sqs
├── Makefile
├── .env.example
├── .golangci.yml
├── .dockerignore
├── .gitignore
├── boilerplate.json             catalog manifest, not copied into the service
├── go.mod
└── go.sum
```

A created service keeps only the drivers it selected. A transport that is not in this tree is added by following [adding a transport](docs/new-transport.md). Switching transport touches one driver package, one `cmd/driver_<name>.go` file and one line of the registry in `cmd/drivers.go`.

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

| File | Content |
| --- | --- |
| `go.mod` | Module path rewritten by the catalog script, Go version equal to the build image. Direct dependencies: `pgx/v5`, `golang.org/x/sync`, `godotenv`, one SDK per driver (`amqp091-go`, `franz-go`, `aws-sdk-go-v2` with `service/sqs`, `cloud.google.com/go/pubsub/v2`), and `testcontainers-go` with its `postgres` and `gcloud` modules and `go-cmp` for tests. `govulncheck` is a `tool` directive, run with `go tool govulncheck`. The catalog script's `go mod tidy` drops the SDKs of removed drivers. |
| `Dockerfile` | Multi-stage build pinned by digest, static binary, distroless final image, non-root user, `WORKDIR /`. `APP_VERSION` is a build argument of the final stage only, so changing it does not invalidate the build cache. Exposes only the [HTTP server](cmd/README.md#http-server) port and runs `worker` by default. |
| `docker-compose.yml` | PostgreSQL 18 for local development, pinned by digest, with a healthcheck, published on `127.0.0.1` only. The schema comes from `make migrate`, not from the container. |
| `docker-compose.<driver>.yml` | The local broker of one driver, pinned by digest: RabbitMQ for `amqp`, `apache/kafka` for `kafka`, the Google Cloud CLI emulator for `pubsub` and ElasticMQ for `sqs`. Removed with its driver. A driver that needs no local broker, such as push, has none. |
| `Makefile` | The [targets](#makefile) below. `up` and `down` pick up every `docker-compose*.yml` present. |
| `.env.example` | Every variable from [config](config/README.md#variables) and the drivers with local development values. `.env` is in `.gitignore`. |
| `.golangci.yml` | golangci-lint v2 with the standard set plus `bodyclose`, `copyloopvar`, `errorlint`, `godox`, `gosec`, `misspell`, `nlreturn`, `noctx`, `nolintlint`, `rowserrcheck`, `sqlclosecheck`, `unconvert`, `unparam`, `whitespace` and `wsl_v5`, `govet` with `shadow`, and the `gofmt` and `goimports` formatters. Lint must end with `0 issues`. |
| `.dockerignore` | Keeps secrets, tests, Markdown, compose files and `boilerplate.json` out of the build context. |
| `.github/workflows/ci.yml` | The [CI workflow](.github/workflows/README.md). |
| `.github/dependabot.yml` | Weekly Dependabot updates for `gomod`, `docker` (the `Dockerfile`), `docker-compose` and `github-actions`, so pinned digests and SHAs do not go stale. |
| `AGENTS.md` | The [rules for agents](AGENTS.md) editing the service. |
| `boilerplate.json` | Catalog manifest: inputs, transport choices and scaffold rules. It stays in the catalog and is not copied into the service. |

```dockerfile
FROM golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280 AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download && go mod verify

COPY . .

RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/app ./cmd

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5

ARG APP_VERSION=dev
ENV APP_VERSION=${APP_VERSION}

WORKDIR /

COPY --from=build /out/app /app

USER nonroot:nonroot
EXPOSE 8080

ENTRYPOINT ["/app"]
CMD ["worker"]
```

The same image runs migrations with `migrate` as the command, as a separate deploy step.

### Makefile

| Target | Command |
| --- | --- |
| `build` | `CGO_ENABLED=0 go build -trimpath -o bin/app ./cmd` |
| `run` | `go run ./cmd worker` |
| `migrate` | `go run ./cmd migrate` |
| `fmt` | `golangci-lint fmt ./...` |
| `lint` | `golangci-lint run ./...` |
| `vuln` | `go tool govulncheck ./...`, with the version pinned by the `tool` directive in `go.mod`. |
| `test` | `go test -race -short ./...`: unit tests, no Docker. |
| `test-all` | `go test -race -count=1 ./...`: every test, needs Docker. |
| `check` | `lint`, `vuln` and `test-all`. Run it before delivering. |
| `up` | `docker compose` with every `docker-compose*.yml`, `up -d --wait`. |
| `down` | The same files, `down --volumes`. |

## Using it with an LLM

Create the service first with the [catalog script](#creating-a-service), then hand the created project over and adapt the request below.

> Read `README.md`, `AGENTS.md` and the READMEs in the reading order. This project was created from the Go event worker template with the **[amqp | kafka | pubsub | push | sqs]** transport and already builds and passes its tests. Replace the example domain `item` with **[domain]**, which consumes **[message types]**, following `docs/new-message-type.md` for each type. Keep the folder tree, file names, dependency graph and contracts described, and keep every README in line with the code you change. Apply `docs/go-style/` for language-level decisions. Do not write comments in code. When done, run `make check` and list which file implements each step of the path of a message.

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
