# Anti-patterns

Mistakes this base exists to prevent. Each one was found in `sync-service` (commit `2b35db8` on `dev`), the service this base was extracted from, so they are real and easy to repeat. Use this list when reviewing code or porting an older service.

Back to [docs](README.md).

## Errors

| Anti-pattern | Where it was seen | Do instead |
| --- | --- | --- |
| Deciding retry or dead-letter by searching the error text for words like `"timeout"`, `"unmarshal"` or `"23505"`. A reworded message silently changes delivery behavior. | `services/lavinmq/retry.go`, `DefaultErrorClassifier` and `DefaultIdempotentClassifier`, with a hand-written `contains` | Sentinels and `errors.Is`, a `Classifier` per domain. See [broker errors](../services/broker/README.md#errorsgo). |
| Returning another domain's error for a routing failure: an unknown message type becomes `user.ErrInvalidUserData`. | `cmd/main.go`, `messageProcessor` | Router sentinels `ErrMalformedEnvelope` and `ErrUnknownType`. See [router](../services/broker/README.md#router-and-envelope). |
| Startup failure logged without its cause and followed by a plain `return`, so the process exits with status 0. Platforms read that as a clean stop. | `cmd/main.go`, `main` | `run() error`, with `main` logging the error and calling `os.Exit(1)`. See [cmd](../cmd/README.md#composition-order). |
| Errors discarded with `_` on shutdown and serialization paths (`_ = app.drain()`, `mustMarshal` ignoring `json.Marshal`). | `cmd/main.go` | Return or log the error once. A discarded error needs a written reason, see [house rules](go-style/README.md#house-rules). |

## Configuration and global state

| Anti-pattern | Where it was seen | Do instead |
| --- | --- | --- |
| Every setting read into package-level variables at program initialization, including a broker URL with default credentials. Tests cannot vary them and init order matters. | `config/env.go` | `DefaultConfig()` per package, called by `cmd`. No credential defaults. See [config](../config/README.md#per-package-configuration). |
| A malformed value silently replaced by the default (`GetEnvAsInt`, `GetEnvAsBool`, `GetEnvAsDuration`). A typo in `PREFETCH_COUNT` goes unnoticed. | `config/env.go` | Conversion errors that stop startup. |
| `.env` located through `runtime.Caller`, which points to the build machine's source path, not to anything inside the image. | `config/dotenv.go` | `LoadDotenv(".env")`, local development only. |
| Transport selection by repeated `if config.SYNC_TRANSPORT == "cloudflare"` checks across startup, readiness and request handling. | `cmd/main.go` | One registry lookup in [drivers.go](../cmd/README.md#driversgo). |

## Concurrency and lifecycle

| Anti-pattern | Where it was seen | Do instead |
| --- | --- | --- |
| One new goroutine per delivery, with concurrency bounded only by the broker prefetch. A prefetch change silently changes parallelism and memory. | `services/lavinmq/consumer.go`, `processMessages` | A fixed pool of workers reading an unbuffered channel. See [worker](../services/broker/README.md#worker). |
| Polling with `time.After(time.Second)` while there is no delivery channel. | `services/lavinmq/consumer.go`, `processMessages` | The subscriber owns reconnection and only sends when it has a delivery. |
| A consumer context created from `context.Background()` inside startup, detached from the signal context. | `cmd/main.go`, `newApplication` | Derive every context from the root context, and use `context.WithoutCancel` only for in-flight settlement. |
| A channel pool scanned with a map iteration on every `GetChannel` call. | `services/lavinmq/connection.go` | One consume channel and one confirm-mode publish channel per session. See [AMQP driver](../services/broker/amqp/README.md). |

## Structure

| Anti-pattern | Where it was seen | Do instead |
| --- | --- | --- |
| The same 148-line `logger.go` with its own `Logger` interface copied into four packages. | `database/`, `services/lavinmq/`, `services/user/`, `services/transcription/` | One `*slog.Logger` injected by `cmd`. |
| `cmd/main.go` holding composition, the HTTP server, readiness, bearer authentication, event validation and per-type adapters in one file. | `cmd/main.go` | `main.go` for the command table, `worker.go` for composition, `drivers.go` for the registry, `http.go` for the server, the push driver for event intake. |
| The messaging package named after one product (`lavinmq`) and exposing its SDK types (`amqp.Delivery`) to `cmd`. | `services/lavinmq/` | The agnostic [broker](../services/broker/README.md) contract with drivers underneath. |
| A mock exported from production code. | `services/transcription/http_client.go`, `MockHTTPClient` | Fakes live in test packages ([interfaces](https://google.github.io/styleguide/go/decisions#interfaces)). |
| Payload decoded into `map[string]interface{}` and fields pulled out by hand with type switches. | `services/user/message.go`, `services/transcription/message.go` | A typed DTO with JSON tags and `ToEntity()` validation. See [message.go](../services/item/README.md#messagego). |

## Tests and delivery

| Anti-pattern | Where it was seen | Do instead |
| --- | --- | --- |
| A hand-written schema string in the test helper, which drifts from the real migrations. | `tests/testdatabase/postgresql.go` | Apply the real migrations. See [testdatabase](../tests/testdatabase/README.md). |
| A single-stage image that copies the whole source tree, builds as root, and declares `EXPOSE 80` while the server listens on `:8080`. | `Dockerfile` | Multi-stage, distroless, non-root, exposing the real port. See [root files](../README.md#root-files). |

## Fixed since, and kept as rules

These problems existed earlier in `sync-service` and were fixed before `2b35db8`. The fixes are rules in this base.

| Earlier problem | Fix kept as a rule |
| --- | --- |
| Logs with emojis and full message bodies | Structured fields, never the body |
| Retry publish without confirmation, which could drop a message | Publisher confirms before acknowledging the original |
| Queues declared by the consumer at startup | Passive preflight by default, see [topology ownership](../services/broker/amqp/README.md#topology-ownership) |
| Message URLs downloaded without restrictions | [URLs from messages](../services/README.md#urls-from-messages) |
