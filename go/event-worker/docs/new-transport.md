# Recipe: new transport

Steps to add a broker driver beyond the five in the template (`amqp`, `kafka`, `pubsub`, `push`, `sqs`), such as NATS JetStream or Azure Service Bus. The domains, the router and the worker do not change.

Back to [docs](README.md).

## 1. Map the semantics

Before writing code, fill this table for the transport and add it to the driver README, as the existing drivers do in the [transport semantics map](../services/broker/README.md#transport-semantics-map).

| Contract | Question to answer |
| --- | --- |
| `Ack` | Which call removes a single message for good? |
| `Retry(delay)` | Can the transport redeliver one message after a delay? If not, what is the closest behavior, and how does the driver document it? |
| `DeadLetter(reason)` | Is there a native dead-letter destination? How is the reason attached? Is the original removed only after the destination confirms? |
| `Attempt` | Where does the delivery count come from: a broker attribute or a header the driver maintains? |
| Fetch limit | How does the driver avoid pulling more than `WORKER_CONCURRENCY` messages? |
| Ordering | What does the transport guarantee, and per which key? |
| Reconnection | Does the SDK reconnect by itself, or must `Subscribe` loop? |

For example, NATS JetStream maps to `Ack()`, `NakWithDelay(delay)`, publishing to a dead-letter subject then `Term()`, and `NumDelivered` from the message metadata. Confirm each call in the SDK documentation before relying on it.

## 2. Create the package

Create `services/broker/<driver>/` with `config.go`, `connection.go`, `subscriber.go`, `delivery.go` and `publisher.go`, plus a file for transport-specific concerns (`topology.go` for AMQP, `offsets.go` for Kafka). Follow the [AMQP driver](../services/broker/amqp/README.md) as the reference shape for a pull transport, and the [push driver](../services/broker/push/README.md) for a transport that calls the service over HTTP. The [Kafka](../services/broker/kafka/README.md) driver shows a transport without per-message acknowledgement, the [SQS](../services/broker/sqs/README.md) driver one whose SDK loads credentials from a default chain, and the [Pub/Sub](../services/broker/pubsub/README.md) driver one whose SDK delivers through a callback.

Rules:

1. Import only `services/broker`, `config` and the SDK. Add the SDK at its latest stable version and keep `govulncheck` clean, as [AGENTS.md](../AGENTS.md) requires.
2. Constructors validate `Config` and return concrete types.
3. Every variable uses the `<DRIVER>_` prefix and appears in the driver README table and in `.env.example`, grouped in its own block.
4. Credentials come from the SDK default chain or a secret manager, never from defaults in code.

## 3. Honor the subscriber contract

Implement the five rules in [Subscriber](../services/broker/README.md#subscriber): reconnect without returning, return `nil` on cancel, never close the channel, keep the session open until `Close`, and bound fetching.

Also implement the two methods `cmd` requires from every driver:

1. `Ping(ctx) error`, called by the readiness route at most once every 2 seconds, in parallel with the database ping. It reports whether the transport can deliver now, within the 3 second probe timeout.
2. `Close() error`, called after `worker.Run` returned. It releases the connection and is safe to call when nothing was opened.

A push transport also implements `http.Handler` and `Path() string`, and `cmd` mounts it on the HTTP server without any other change.

## 4. Register it

Create `cmd/driver_<name>.go` with one constructor that reads the driver `DefaultConfig()`, as `cmd/driver_amqp.go` does. A driver whose constructor needs the context, such as `sqs` or `pubsub`, uses the `ctx` argument instead of discarding it:

```go
func newAMQPSubscriber(_ context.Context, logger *slog.Logger) (subscriber, error) {
	cfg, err := amqp.DefaultConfig()
	if err != nil {
		return nil, err
	}

	return amqp.NewSubscriber(cfg, logger)
}
```

Then add one line to the registry in [cmd/drivers.go](../cmd/README.md#driversgo). The line must be the only one in the file that contains `"<name>":`, because the catalog script removes the driver by that text:

```go
var drivers = map[string]driverFactory{
	"amqp":   newAMQPSubscriber,
	"kafka":  newKafkaSubscriber,
	"pubsub": newPubSubSubscriber,
	"push":   newPushSubscriber,
	"sqs":    newSQSSubscriber,
}
```

`BROKER_DRIVER=<name>` now selects it.

## 5. Local broker

When the transport needs a local broker or emulator, add `docker-compose.<name>.yml` at the root with the service, ports published on `127.0.0.1` only, a healthcheck, and the image pinned by tag and digest, as `docker-compose.amqp.yml` does. `make up` and `make down` pick up every `docker-compose*.yml`, so the `Makefile` does not change. Use the same image tag in the integration tests.

## 6. Test

Create `tests/<driver>/` with `contract_test.go` calling [testbroker.Run](../tests/testbroker/README.md) with a factory that creates a subscriber and a publisher on a fresh queue or topic, plus tests for what the suite leaves to each driver: reconnection, the failure destination, `Ping` and `Config.Validate`. Integration tests skip under `-short`. Follow [tests/amqp](../tests/amqp/README.md) or [tests/kafka](../tests/kafka/README.md) for the container setup, and [tests/pubsub](../tests/pubsub/README.md) for an emulator. The driver is done when `make check` passes.

## 7. Add it to the catalog manifest

Add a choice to the `transports` option in [boilerplate.json](../boilerplate.json), so the catalog script can remove the driver from projects that do not select it:

```json
{
  "value": "amqp",
  "label": "AMQP 0.9.1 (RabbitMQ, LavinMQ)",
  "hint": "Queues with routing through exchanges, per-message retry delay and a dead-letter queue.",
  "paths": ["services/broker/amqp", "tests/amqp", "cmd/driver_amqp.go", "docker-compose.amqp.yml"],
  "lines": [{ "file": "cmd/drivers.go", "contains": "\"amqp\":" }],
  "env_prefixes": ["AMQP_"]
}
```

| Key | Content for a new driver |
| --- | --- |
| `paths` | The driver package, its test folder, `cmd/driver_<name>.go` and `docker-compose.<name>.yml` when it exists. |
| `lines` | The registry line in `cmd/drivers.go`, matched by `"<name>":`. |
| `env_prefixes` | The `<DRIVER>_` prefix of its variables in `.env.example`. |

When the driver reads `SERVICE_NAME` with an `event-worker` default in its `config.go`, the existing `services/broker/*/config.go` replace rule already rewrites it. Run `python3 scripts/catalog.py validate` from the catalog root, then create a project with and without the new choice to confirm both build.
