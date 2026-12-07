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

	return fmt.Errorf("load %s: %w", path, err)
}
```

`godotenv.Load` does not override variables that are already set, so the real environment always wins over the file.

## Per-package configuration

Every package that needs configuration declares a `Config` struct, a `DefaultConfig() (Config, error)` that reads the environment when called, and a `Validate() error` backed by its own sentinels. `cmd` calls every `DefaultConfig` before opening any connection.

```go
type Config struct {
	URL            string
	MaxConnections int32
	ConnectTimeout time.Duration
}

func DefaultConfig() (Config, error) {
	connectTimeout, err := config.Duration("DATABASE_CONNECT_TIMEOUT", 10*time.Second)
	if err != nil {
		return Config{}, err
	}

	return Config{
		URL:            config.String("DATABASE_URL", ""),
		ConnectTimeout: connectTimeout,
	}, nil
}
```

Rules:

1. No package-level variables computed in `init` or in a package `var`. Reading happens in `DefaultConfig`, called by `cmd`. This keeps tests independent, as required by the [global state](https://google.github.io/styleguide/go/best-practices#global-state) guidance.
2. An invalid value is an error. Never silently replace a malformed value with the default.
3. No credential has a default in code. Broker and database URLs start empty and `Validate` requires them.
4. Do not locate `.env` with `runtime.Caller`. The source path does not exist inside the image.

## Variables

General variables, read by `cmd`, [services/broker](../services/broker/README.md#configgo) and [database](../database/README.md#configgo):

| Variable | Default | Use |
| --- | --- | --- |
| `SERVICE_NAME` | `event-worker` | `service` log field, database `application_name`, consumer tag. |
| `APP_VERSION` | `dev` | `version` log field. |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. |
| `BROKER_DRIVER` | `amqp` | Key of the registry in [cmd/drivers.go](../cmd/README.md#driversgo). |
| `WORKER_ENABLED` | `true` | `false` starts in [standby](../cmd/README.md#standby-mode): connected, ready, not consuming. |
| `HTTP_PORT` | `8080` | Port of the optional [HTTP server](../cmd/README.md#http-server). |
| `WORKER_CONCURRENCY` | `4` | Number of workers and limit of in-flight messages. |
| `WORKER_HANDLER_TIMEOUT` | `30s` | Maximum handler time per message. |
| `WORKER_SETTLE_TIMEOUT` | `10s` | Maximum time for `Ack`, `Retry` or `DeadLetter`. |
| `RETRY_MAX_ATTEMPTS` | `4` | Total attempts, counting the first delivery. |
| `RETRY_BASE_DELAY` | `1s` | Delay before the first retry. |
| `RETRY_MAX_DELAY` | `30s` | Ceiling of the exponential delay. |
| `DATABASE_URL` | empty | PostgreSQL DSN. Required. |
| `DATABASE_MAX_CONNS` | `10` | Pool ceiling. Keep it above `WORKER_CONCURRENCY`. |
| `DATABASE_MIN_CONNS` | `1` | Connections kept open. |
| `DATABASE_CONNECT_TIMEOUT` | `10s` | Connection and initial ping timeout. |

Each transport uses its own prefix, listed in the driver README: [AMQP_*](../services/broker/amqp/README.md#variables), [KAFKA_*](../services/broker/kafka/README.md#variables), [SQS_*](../services/broker/sqs/README.md#variables), [PUBSUB_*](../services/broker/pubsub/README.md#variables), [PUSH_*](../services/broker/push/README.md#variables).
