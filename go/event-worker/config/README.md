# config

Typed reading of environment variables. This package only reads and converts values. The package that owns a configuration decides which variables exist, their defaults and their rules, through `DefaultConfig()` and `Validate()`.

| File | Responsibility |
| --- | --- |
| `env.go` | `String`, `Int`, `Bool` and `Duration`. Conversions return an `error` naming the variable. |
| `dotenv.go` | `LoadDotenv(path)` loads `.env` when the file exists and ignores its absence. Local development only. |

Back to the [base README](../README.md). Used by [database](../database/README.md#configgo), [services/broker](../services/broker/README.md#configgo) and the drivers.

## env.go

```go
func String(key, fallback string) string {
	value, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(value) == "" {
		return fallback
	}

	return strings.TrimSpace(value)
}

func Duration(key string, fallback time.Duration) (time.Duration, error) {
	value := String(key, "")
	if value == "" {
		return fallback, nil
	}

	parsed, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}

	return parsed, nil
}
```

`Int` and `Bool` follow the same shape with `strconv.Atoi` and `strconv.ParseBool`.

## dotenv.go

```go
func LoadDotenv(path string) error {
	err := godotenv.Load(path)
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return fmt.Errorf("load %s: %w", path, pathErr.Err)
	}

	return fmt.Errorf("load %s: %w", path, ErrInvalidDotenv)
}
```

`godotenv.Load` does not override variables that are already set, so the real environment always wins over the file.

A file that cannot be read returns the underlying `fs` error, such as a permission error. A syntax error returns the `ErrInvalidDotenv` sentinel instead of the parser error, because the parser quotes the offending line and that line can hold a secret. The file content never reaches the logs.

## Per-package configuration

Every package that needs configuration declares a `Config` struct, a `DefaultConfig() (Config, error)` that reads the environment when called, and a `Validate() error` backed by its own sentinels. `cmd` reads the process, database and worker configuration before opening any connection, and each driver factory reads its own when it creates the subscriber. Constructors and `Connect` call `Validate`. The database configuration, trimmed:

```go
type Config struct {
	URL             string
	ApplicationName string
	MaxConnections  int32
	MinConnections  int32
	ConnectTimeout  time.Duration
}

func DefaultConfig() (Config, error) {
	maxConnections, err := config.Int("DATABASE_MAX_CONNS", 10)
	if err != nil {
		return Config{}, err
	}

	minConnections, err := config.Int("DATABASE_MIN_CONNS", 1)
	if err != nil {
		return Config{}, err
	}

	connectTimeout, err := config.Duration("DATABASE_CONNECT_TIMEOUT", 10*time.Second)
	if err != nil {
		return Config{}, err
	}

	if maxConnections < 0 || maxConnections > maxPoolSize || minConnections < 0 || minConnections > maxPoolSize {
		return Config{}, fmt.Errorf("%w: accepted range is 0 to %d", ErrInvalidPoolBounds, maxPoolSize)
	}

	return Config{
		URL:             config.String("DATABASE_URL", ""),
		ApplicationName: config.String("SERVICE_NAME", "event-worker"),
		MaxConnections:  int32(maxConnections),
		MinConnections:  int32(minConnections),
		ConnectTimeout:  connectTimeout,
	}, nil
}
```

Rules:

1. No package-level variables computed in `init` or in a package `var`. Reading happens in `DefaultConfig`, called by `cmd`. This keeps tests independent, as required by the [global state](https://google.github.io/styleguide/go/best-practices#global-state) guidance.
2. An invalid value is an error. Never silently replace a malformed value with the default.
3. No credential has a default in code. Broker and database URLs start empty and `Validate` requires them.
4. Do not locate `.env` with `runtime.Caller`. The source path does not exist inside the image.

## Variables

General variables, read by `cmd`, [services/broker](../services/broker/README.md#configgo) and [database](../database/README.md#configgo). Values are trimmed, and an empty value counts as unset. `.env.example` lists all of them with local development values.

| Variable | Default | Use |
| --- | --- | --- |
| `SERVICE_NAME` | `event-worker` | `service` log field, `service` in the readiness answer, database `application_name` and AMQP consumer tag. The catalog script replaces the default with the service name. |
| `APP_VERSION` | `dev` | `version` log field. The `Dockerfile` sets it from the `APP_VERSION` build argument. |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. Any other value stops startup with the list of accepted levels. |
| `BROKER_DRIVER` | none | Key of the registry in [cmd/drivers.go](../cmd/README.md#driversgo), such as `amqp`, `kafka`, `pubsub`, `push` or `sqs`. Required: an empty or unknown value stops startup with the list of registered drivers. |
| `WORKER_ENABLED` | `true` | `false` starts in [standby](../cmd/README.md#standby-mode): connected, answering probes, not consuming. |
| `HTTP_PORT` | `8080` | Port of the [HTTP server](../cmd/README.md#http-server), from 1 to 65535. |
| `WORKER_CONCURRENCY` | `4` | Number of workers and limit of in-flight messages. |
| `WORKER_HANDLER_TIMEOUT` | `30s` | Maximum handler time per message. |
| `WORKER_SETTLE_TIMEOUT` | `10s` | Maximum time for `Ack`, `Retry` or `DeadLetter`. With the handler timeout, it sets the shutdown grace. |
| `RETRY_MAX_ATTEMPTS` | `4` | Total attempts, counting the first delivery. |
| `RETRY_BASE_DELAY` | `1s` | Delay before the first retry. |
| `RETRY_MAX_DELAY` | `30s` | Ceiling of the exponential delay. Must not be below `RETRY_BASE_DELAY`. |
| `DATABASE_URL` | empty | PostgreSQL URL. Required. Must parse and must set `sslmode` to `disable`, `require`, `verify-ca` or `verify-full`. See [transport security](#transport-security). |
| `DATABASE_MAX_CONNS` | `10` | Pool ceiling, at least 1. Keep it above `WORKER_CONCURRENCY`. |
| `DATABASE_MIN_CONNS` | `1` | Connections kept open, not above `DATABASE_MAX_CONNS`. |
| `DATABASE_CONNECT_TIMEOUT` | `10s` | Connection and initial ping timeout. |

Each transport uses its own prefix, listed in the driver README: [AMQP_*](../services/broker/amqp/README.md#variables), [KAFKA_*](../services/broker/kafka/README.md#variables), [PUBSUB_*](../services/broker/pubsub/README.md#variables), [PUSH_*](../services/broker/push/README.md#variables) and [SQS_*](../services/broker/sqs/README.md#variables). Only the selected driver reads its variables.

## Transport security

The code enforces one rule: `DATABASE_URL` must name its `sslmode` explicitly. Without it, the PostgreSQL driver default tries TLS and silently falls back to clear text, so [database `Validate`](../database/README.md#configgo) rejects a URL without one. The Kafka driver also refuses `KAFKA_SASL_MECHANISM=PLAIN` without `KAFKA_TLS=true`.

Everything else is the operator's choice, and production should take the encrypted option:

| Link | Production setting |
| --- | --- |
| Database | `sslmode=verify-full` in `DATABASE_URL`, which checks the certificate and the host name. `disable` is for the local compose only. |
| AMQP | An `amqps://` scheme in `AMQP_URL`. |
| Kafka | `KAFKA_TLS=true`. |
| SQS | `https://` in `SQS_QUEUE_URL`, `SQS_DLQ_URL` and `SQS_ENDPOINT`. `Validate` also accepts `http://`, which exists for the local emulator. |
| HTTP port | TLS terminated in front of `HTTP_PORT` (ingress, load balancer or sidecar). The server speaks plain HTTP, and the push driver receives `PUSH_BEARER_TOKEN` in a header, so the token must never cross a network in clear text. |
