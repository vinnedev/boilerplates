# cmd

Process entry point. It is the only package that knows every other one: it reads configuration, creates clients, picks the driver, builds the router from the domains and hands everything to the worker. It holds no business rule and no transport detail.

| File | Responsibility |
| --- | --- |
| `main.go` | `main` calls `run() error` and exits with status 1 on error. `run` wires the process in the order below. |
| `drivers.go` | Driver registry as a `map[string]driverFactory`, selected by `BROKER_DRIVER`. The only line that changes when switching transport. |
| `http.go` | Optional [HTTP server](#http-server) for readiness and for the push driver. |

Back to the [base README](../README.md). Depends on [config](../config/README.md), [database](../database/README.md), [services/broker](../services/broker/README.md) and the [domains](../services/README.md).

## Composition order

1. Load `.env` when it exists, for local development only ([config](../config/README.md#dotenvgo)).
2. Build the JSON `*slog.Logger` with `service`, `version` and the level from `LOG_LEVEL`.
3. Create the root context with `signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)`.
4. Read and validate every configuration. Any error stops here.
5. Connect to the database and `defer pool.Close()`.
6. Create the driver subscriber and `defer` its `Close()`.
7. Build repositories and domain services through constructors.
8. Build the `broker.Router` with one route per message type.
9. Build the `broker.Worker` with the `Classifier` of each domain.
10. Call `worker.Run(ctx)` and return its error.

Startup errors travel back to `main`, which logs one actionable message and exits, as the Google guide recommends in [program initialization](https://google.github.io/styleguide/go/best-practices#program-initialization). Nothing below `main` calls `os.Exit`, `log.Fatal` or `panic`.

```go
func main() {
	if err := run(); err != nil {
		slog.Error("worker stopped", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

func run() error {
	if err := config.LoadDotenv(".env"); err != nil {
		return err
	}

	logger := newLogger()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	databaseConfig, err := database.DefaultConfig()
	if err != nil {
		return err
	}

	workerConfig, err := broker.DefaultWorkerConfig()
	if err != nil {
		return err
	}

	pool, err := database.Connect(ctx, databaseConfig)
	if err != nil {
		return err
	}

	defer pool.Close()

	subscriber, err := newSubscriber(config.String("BROKER_DRIVER", "amqp"), logger)
	if err != nil {
		return err
	}

	defer closeWithLog(subscriber, logger)

	items := item.NewService(item.NewPostgresRepository(pool), logger)

	router := broker.NewRouter(map[string]broker.Route{
		item.MessageTypeSynced: broker.JSONRoute(items.Sync),
	})

	worker, err := broker.NewWorker(subscriber, router.Handle, workerConfig, logger, item.IsPermanent)
	if err != nil {
		return err
	}

	logger.Info("worker started")

	return worker.Run(ctx)
}
```

## Logger

The level comes from a lookup table, and this is the only logger in the process. Every package receives the same `*slog.Logger` through its constructor.

```go
var logLevels = map[string]slog.Level{
	"debug": slog.LevelDebug,
	"info":  slog.LevelInfo,
	"warn":  slog.LevelWarn,
	"error": slog.LevelError,
}

func newLogger() *slog.Logger {
	level, ok := logLevels[config.String("LOG_LEVEL", "info")]
	if !ok {
		level = slog.LevelInfo
	}

	handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level})

	return slog.New(handler).With(
		slog.String("service", config.String("SERVICE_NAME", "event-worker")),
		slog.String("version", config.String("APP_VERSION", "dev")),
	)
}
```

## drivers.go

The registry turns the transport choice into a `map` lookup. Adding Kafka, SQS or Pub/Sub means creating the driver package and adding one entry, without touching `run`.

```go
type subscriber interface {
	broker.Subscriber
	io.Closer
}

type driverFactory func(logger *slog.Logger) (subscriber, error)

var drivers = map[string]driverFactory{
	"amqp": newAMQPSubscriber,
}

func newSubscriber(name string, logger *slog.Logger) (subscriber, error) {
	factory, ok := drivers[name]
	if !ok {
		return nil, fmt.Errorf("unknown broker driver %q", name)
	}

	return factory(logger)
}

func newAMQPSubscriber(logger *slog.Logger) (subscriber, error) {
	cfg, err := amqp.DefaultConfig()
	if err != nil {
		return nil, err
	}

	return amqp.NewSubscriber(cfg, logger)
}
```

A push driver is registered the same way. After building the subscriber, `run` checks `subscriber.(http.Handler)` and mounts it on the [HTTP server](#http-server) when the assertion holds, so no transport name is compared anywhere.

The final repository keeps only the drivers the service actually uses, so it does not carry SDKs for transports it never talks to. The registry is package-level state in a binary and is never mutated after startup, which passes the [global state litmus tests](https://google.github.io/styleguide/go/best-practices#litmus-tests).

## Shutdown

The sequence guarantees that no in-flight message loses its settlement.

1. `SIGTERM` cancels the root context.
2. The driver stops receiving (cancels the consumer, stops polling, leaves `Receive`) and `Subscribe` returns.
3. The worker closes the delivery channel, and each worker finishes its current message with the settle context, which the signal does not cancel.
4. `worker.Run` returns, and the `defer` calls close the subscriber and then the pool.

The longest shutdown is `WORKER_HANDLER_TIMEOUT + WORKER_SETTLE_TIMEOUT`. Set the platform termination grace period (for example `terminationGracePeriodSeconds`) above that value.

## HTTP server

A pure pull worker needs no port, but most platforms probe one: Kubernetes, Cloud Run, and Cloudflare Containers through `pingEndpoint`. When the platform probes, or when the [push driver](../services/broker/push/README.md) is used, `cmd` adds `http.go` with an `http.Server` on `HTTP_PORT`, started in the same `errgroup` as the worker and stopped with `Shutdown` on the same context.

| Route | Answer |
| --- | --- |
| `GET /ready` | `200` with a JSON status when the database pings and the subscriber is connected (and consuming, unless in standby), `503` otherwise. `Cache-Control: no-store`. |
| `POST <PUSH_PATH>` | Mounted only when the selected driver implements `http.Handler`, which is the push driver. |

```go
type readiness struct {
	Service   string `json:"service"`
	Ready     bool   `json:"ready"`
	Mode      string `json:"mode"`
	Transport string `json:"transport"`
	Database  bool   `json:"database"`
	Broker    bool   `json:"broker"`
}
```

Server timeouts are explicit: `ReadHeaderTimeout`, `ReadTimeout`, `IdleTimeout`, and a `WriteTimeout` above the push wait plus the handler and settle timeouts. Every other path answers `404`.

## Standby mode

`WORKER_ENABLED=false` starts the process, connects to the database and the broker, serves `/ready` with `mode: standby`, and never consumes. `sync-service` uses this to keep a warm second runtime that takes over by flipping one variable. In `run`, standby skips `worker.Run` and waits for the context instead.
