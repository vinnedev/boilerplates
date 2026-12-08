# cmd

Process entry point. It is the only package that knows every other one: it reads configuration, creates clients, picks the driver, builds the router from the domains and hands everything to the worker. It holds no business rule and no transport detail.

| File | Responsibility |
| --- | --- |
| `main.go` | `main` calls `run`, which loads `.env`, builds the logger and dispatches to a command from a lookup table. Exits with status 1 on error. |
| `logger.go` | The only logger of the process: JSON `slog` with `service` and `version`. An unknown `LOG_LEVEL` is a startup error. |
| `settings.go` | Process settings read once: service name, driver, HTTP port, worker mode. |
| `worker.go` | `runWorker`: the composition below. The file to edit when a domain or a route is added. |
| `migrate.go` | `runMigrate`: connects and applies the [migrations](../database/README.md#migrations). |
| `drivers.go` | Driver registry as a `map[string]driverFactory`, selected by `BROKER_DRIVER`. |
| `driver_<name>.go` | One constructor per driver, such as `driver_amqp.go`. Removing a transport means deleting its file and its line in the registry. |
| `http.go` | [HTTP server](#http-server) for liveness, readiness and the push driver. |
| `http_test.go` | In-package tests of the routes, the shared readiness result, the settings, the log level and the registry. |

Back to the [base README](../README.md). Depends on [config](../config/README.md), [database](../database/README.md), [services/broker](../services/broker/README.md) and the [domains](../services/README.md).

## Commands

```go
var commands = map[string]command{
	"worker":  runWorker,
	"migrate": runMigrate,
}
```

The binary runs `worker` by default and `migrate` as a separate deploy step: `./app migrate`. Both receive the root context created by `signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)`. A new operational task, such as a dead-letter replay, is one more entry in this table.

Startup errors travel back to `main`, which logs one actionable message and exits, as the Google guide recommends in [program initialization](https://google.github.io/styleguide/go/best-practices#program-initialization). Nothing below `main` calls `os.Exit`, `log.Fatal` or `panic`.

```go
func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("service stopped", slog.String("error", err.Error()))
		os.Exit(1)
	}
}
```

## Composition order

`runWorker` wires the process in this order:

1. Read and validate every configuration: process settings, database, worker. Any error stops here, before a connection is opened.
2. Connect to the database and `defer pool.Close()`.
3. Create the driver subscriber and `defer` its `Close()`.
4. Build repositories and domain services through constructors.
5. Build the `broker.Router` with one route per message type.
6. Build the `broker.Worker` with the `Classifier` of each domain.
7. Start the HTTP server and the worker in one `errgroup` and wait for both.

```go
items := item.NewService(item.NewPostgresRepository(pool), logger)

router := broker.NewRouter(map[string]broker.Route{
	item.MessageTypeSynced: broker.JSONRoute(items.Sync),
})

worker, err := broker.NewWorker(source, router.Handle, workerConfig, logger, item.IsPermanent)
if err != nil {
	return err
}

server := newServer(process, pool, source)
group, groupCtx := errgroup.WithContext(ctx)

group.Go(func() error {
	return serve(groupCtx, server, process.ShutdownGrace)
})

group.Go(func() error {
	if !process.WorkerEnabled {
		<-groupCtx.Done()

		return nil
	}

	return worker.Run(groupCtx)
})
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

func newLogger() (*slog.Logger, error) {
	name := config.String("LOG_LEVEL", "info")

	level, ok := logLevels[name]
	if !ok {
		return nil, fmt.Errorf("%w: LOG_LEVEL is %q, want one of %v", errInvalidSettings, name, slices.Sorted(maps.Keys(logLevels)))
	}
```

An unknown value, such as `LOG_LEVEL=verbose`, stops startup with the list of accepted levels instead of silently falling back to `info`.

## drivers.go

The registry turns the transport choice into a `map` lookup. Adding a transport means creating the driver package, a `driver_<name>.go` constructor and one entry here, without touching `runWorker`.

```go
type subscriber interface {
	broker.Subscriber
	io.Closer
	Ping(ctx context.Context) error
}

type driverFactory func(ctx context.Context, logger *slog.Logger) (subscriber, error)

var drivers = map[string]driverFactory{
	"amqp":   newAMQPSubscriber,
	"kafka":  newKafkaSubscriber,
	"pubsub": newPubSubSubscriber,
	"push":   newPushSubscriber,
	"sqs":    newSQSSubscriber,
}
```

`BROKER_DRIVER` has no default: an empty or unknown value stops startup with the list of registered drivers. `Ping` is what the readiness route calls, so every driver reports whether its transport is reachable.

A push driver is registered the same way. `newServer` checks whether the subscriber also implements `http.Handler` with a `Path()` and mounts it when it does, so no transport name is compared anywhere.

The final repository keeps only the drivers the service actually uses, so it does not carry SDKs for transports it never talks to. The registry is package-level state in a binary and is never mutated, which passes the [global state litmus tests](https://google.github.io/styleguide/go/best-practices#litmus-tests).

## Shutdown

The sequence guarantees that no in-flight message loses its settlement.

1. `SIGTERM` cancels the root context.
2. The driver stops receiving (cancels the consumer, stops polling, leaves `Receive`) and `Subscribe` returns.
3. The worker closes the delivery channel, and each worker finishes its current message with the settle context, which the signal does not cancel.
4. The HTTP server stops accepting connections and waits for requests in flight, which matters for the push driver.
5. Both goroutines return, `runWorker` logs `service stopped`, and the `defer` calls close the subscriber and then the pool.

`run` registers `context.AfterFunc(ctx, stop)`, so the signal handler is released as soon as the first signal cancels the context. A second `SIGTERM` or `Ctrl+C` then ends the process at once, which is the way out when a drain hangs.

```go
ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
defer stop()

context.AfterFunc(ctx, stop)
```

The longest shutdown is `WORKER_HANDLER_TIMEOUT + WORKER_SETTLE_TIMEOUT`, which is also the grace given to the HTTP server. Set the platform termination grace period (for example `terminationGracePeriodSeconds`) above that value.

## HTTP server

Most platforms probe a port: Kubernetes, Cloud Run, and Cloudflare Containers through `pingEndpoint`. `http.go` starts an `http.Server` on `HTTP_PORT` in the same `errgroup` as the worker.

| Route | Answer |
| --- | --- |
| `GET /live` | `204` while the process runs. For liveness probes: it never touches a dependency. |
| `GET /ready` | `200` with a JSON status when the database and the subscriber answer `Ping`, `503` otherwise. `Cache-Control: no-store`. |
| `POST <PUSH_PATH>` | Mounted only when the selected driver is the [push driver](../services/broker/push/README.md). |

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

`/ready` does not hit the dependencies on every request. `health.probe` keeps one result for `probeInterval` (2s) behind a mutex, so concurrent probes share it. When the result is stale it pings the database and the broker in parallel under `probeTimeout` (3s), on a context detached from the request, so a probe that disconnects early does not record a false failure.

```go
probeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), probeTimeout)
defer cancel()

database := make(chan bool, 1)

go func() {
	database <- h.database.Ping(probeCtx) == nil
}()

status := readiness{
	Service:   h.process.Service,
	Mode:      h.process.mode(),
	Transport: h.process.Driver,
	Broker:    h.broker.Ping(probeCtx) == nil,
}
status.Database = <-database
status.Ready = status.Database && status.Broker
```

Server timeouts are explicit: `ReadHeaderTimeout`, `ReadTimeout`, `IdleTimeout`, a header size limit, and a `WriteTimeout` above the handler and settle timeouts. Every other path answers `404`. The port serves probes and the push route only, so keep it off the public internet.

## Standby mode

`WORKER_ENABLED=false` starts the process, connects to the database, answers `/ready` with `mode: standby` and never consumes. `Ping` still checks the broker, so a standby replica is ready only when it could take over. With the push driver there is no upstream to check: the route stays mounted and answers `503` with `Retry-After` until a worker subscribes. `sync-service` uses this to keep a warm second runtime that takes over by flipping one variable.
