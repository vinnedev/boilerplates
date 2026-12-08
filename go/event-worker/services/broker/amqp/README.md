# services/broker/amqp

Reference driver for AMQP 0.9.1, compatible with RabbitMQ and LavinMQ. It generalizes `services/lavinmq` from `sync-service`: the same topology of main queue, `.retry` and `.dlq`, now behind the [services/broker](../README.md) contract.

SDK: `github.com/rabbitmq/amqp091-go`, imported as `amqp091` so it does not collide with the package name ([import renaming](https://google.github.io/styleguide/go/decisions#import-renaming)). The driver is verified by the integration tests against `rabbitmq:4-management-alpine` and `cloudamqp/lavinmq:2.12.1`.

| File | Responsibility |
| --- | --- |
| `config.go` | `Config`, `DefaultConfig()`, `Validate()` and the derived names `RetryQueue()` and `DeadLetterQueue()`. Valid exchange types in a `map`. `Validate` parses the URL with `amqp091.ParseURI` and never echoes it. |
| `connection.go` | `session`: connection, consume channel and publish channel in confirm mode. `dial` connects with `AMQP_HEARTBEAT` and a dial deadline of `AMQP_CONNECT_TIMEOUT` bounded by the caller's context, then `open` prepares the topology and opens both channels. `publishConfirmed` publishes and waits for the broker confirm. |
| `topology.go` | `prepareTopology` on a temporary channel: passive preflight of the queues, or their declaration with the exchange and binding, depending on [topology ownership](#topology-ownership). |
| `subscriber.go` | `Subscriber`: session reused while open, reconnect loop, `basic.qos`, `basic.consume`, cancellation on shutdown, `Ping` and `Close`. |
| `delivery.go` | `broker.Delivery` implementation, the routing headers dropped on republish, and the conversion from `amqp091.Delivery` to `broker.Message`. |
| `publisher.go` | `Publisher` with an on-demand session, confirmed publishing and redial after a failure. |

Back to [services/broker](../README.md). Tests in [tests/amqp](../../../tests/amqp/README.md).

## Topology

```
producer ──► [optional exchange] ──binding──► <queue>
                                                 │
                     transient failure           │ permanent failure or retries exhausted
                 ┌───────────────────────────────┼───────────────────────────────┐
                 ▼                               │                               ▼
          <queue>.retry                          │                         <queue>.dlq
   (per-message expiration,                      │                 (headers with reason,
    DLX "" → <queue>)  ─────── expires ──────────┘                  origin queue and time)
```

| Queue | Arguments |
| --- | --- |
| `<queue>` | Durable, no extra arguments. |
| `<queue>.retry` | Durable, `x-dead-letter-exchange: ""` and `x-dead-letter-routing-key: <queue>`. No consumers. |
| `<queue>.dlq` | Durable, no automatic consumers. Reprocessing is a human decision. |

## Topology ownership

| `AMQP_DECLARE_TOPOLOGY` | Behavior | Use |
| --- | --- | --- |
| `false` (default) | Preflight with `QueueDeclarePassive` for the three queues, and `ExchangeDeclarePassive` when `AMQP_EXCHANGE` is set, when a session opens. A missing queue or exchange fails the session with a clear error, `Ping` reports it, and the subscriber keeps retrying. | Shared and production brokers, where infrastructure code owns queues, policies and permissions. `sync-service` moved to this mode. |
| `true` | Declares the queues, the optional exchange and the binding with the arguments above. | Local development and integration tests. |

Both modes run on a temporary channel that `open` creates and closes before the consume and publish channels exist. A failed passive declaration closes the channel it ran on, so it never takes down a channel the session keeps. The passive preflight checks the three queues only, not the exchange or the binding.

```go
func prepareTopology(connection *amqp091.Connection, cfg Config) error {
	channel, err := connection.Channel()
	if err != nil {
		return fmt.Errorf("open topology channel: %w", err)
	}

	if err := topologyModes[cfg.DeclareTopology](channel, cfg); err != nil {
		return err
	}

	if err := channel.Close(); err != nil {
		return fmt.Errorf("close topology channel: %w", err)
	}

	return nil
}
```

Declaring with different arguments than an existing queue fails with `PRECONDITION_FAILED`, which is one more reason to leave declaration to infrastructure outside development.

The code default is `false`, but `.env.example` sets `AMQP_DECLARE_TOPOLOGY=true` so `make up` followed by `make run` works against an empty local broker. Production environments leave it unset.

## Retry and DeadLetter

1. `Retry(delay)` copies body, properties and headers except the routing headers, sets `x-attempt = Attempt + 1`, sets `Expiration` to the delay in milliseconds (at least 1) and publishes to `<queue>.retry` through the default exchange. After the confirm, it acks the original.
2. `DeadLetter(reason)` sets `x-dead-letter-reason`, `x-original-queue` and `x-failed-at` (RFC 3339 in UTC), publishes to `<queue>.dlq` and, after the confirm, acks the original.
3. If the publish fails, the broker returns the message as unroutable or the confirm is negative, it waits `AMQP_RECONNECT_DELAY` (or until the settle context ends), nacks the original with `requeue=true` and returns the error.

```go
func (d *delivery) forward(ctx context.Context, queue string, publishing amqp091.Publishing) error {
	if err := d.session.publishConfirmed(ctx, "", queue, publishing); err != nil {
		d.pause(ctx)

		_ = d.raw.Nack(false, true)

		if d.session.publish.IsClosed() {
			_ = d.session.close()
		}

		return err
	}

	return d.Ack(ctx)
}
```

A confirm alone is not enough. RabbitMQ and LavinMQ confirm a message they could not route to any queue, so a deleted `.retry` or `.dlq` queue would turn `Retry` and `DeadLetter` into silent loss. Every publish is therefore `mandatory`: the broker sends `basic.return` before the `basic.ack` of an unroutable message, and `publishConfirmed` fails with `ErrUnroutable` when it sees one.

```go
func (s *session) publishConfirmed(ctx context.Context, exchange, key string, publishing amqp091.Publishing) error {
	s.publishing.Lock()
	defer s.publishing.Unlock()

	s.returned()

	confirmation, err := s.publish.PublishWithDeferredConfirmWithContext(ctx, exchange, key, true, false, publishing)
	if err != nil {
		return fmt.Errorf("publish to %q/%q: %w", exchange, key, err)
	}

	unroutable, err := s.await(ctx, confirmation)
	if err != nil {
		return fmt.Errorf("await confirm for %q/%q: %w", exchange, key, err)
	}

	if unroutable {
		return fmt.Errorf("%w: %q/%q", ErrUnroutable, exchange, key)
	}

	if !confirmation.Acked() {
		return fmt.Errorf("%w: %q/%q", ErrNotConfirmed, exchange, key)
	}

	return nil
}

func (s *session) await(ctx context.Context, confirmation *amqp091.DeferredConfirmation) (bool, error) {
	returns := s.returns
	unroutable := false

	for {
		select {
		case _, received := <-returns:
			if !received {
				returns = nil

				continue
			}

			unroutable = true
		case <-confirmation.Done():
			return s.returned() || unroutable, nil
		case <-ctx.Done():
			return false, ctx.Err()
		}
	}
}

func (s *session) returned() bool {
	found := false

	for {
		select {
		case _, received := <-s.returns:
			if !received {
				return found
			}

			found = true
		default:
			return found
		}
	}
}
```

Publishes on one session are serialized by a mutex, which is what lets a return be attributed to the publish in flight without tagging messages. The cost is one broker round trip per publish on a session. That is irrelevant for retries and dead letters, and a service that publishes at high volume should use several `Publisher` values or batch at a higher level.

The pause matters when `.retry` or `.dlq` is broken, for example deleted or without permissions. The requeued message comes straight back to the same worker, so without it the worker would spin on publish, fail and requeue as fast as the broker answers. With it, each failing message costs one reconnect delay, and the error log repeats at that pace until the queue is fixed.

Both `Retry` and `DeadLetter` build their headers with `headers()`, which copies the original headers except `CC` and `BCC`. RabbitMQ and LavinMQ read those two as sender-selected distribution: extra routing keys the message is also delivered to. A publisher that set `CC` on the original would otherwise make the worker copy the message into any queue of its choice when it forwards to `.retry` or `.dlq`. The `Publisher` drops the same two headers in `toPublishing`.

```go
var routingHeaders = map[string]struct{}{
	"CC":  {},
	"BCC": {},
}

func (d *delivery) headers() amqp091.Table {
	headers := amqp091.Table{}

	for key, value := range d.raw.Headers {
		if _, routing := routingHeaders[key]; routing {
			continue
		}

		headers[key] = value
	}

	return headers
}
```

The ignored `Nack` error is intentional: the publish error is the one returned, and a failed nack means the connection is gone, in which case the broker requeues the message anyway.

Known limit: in RabbitMQ, messages with their own TTL expire only when they reach the head of the queue. A message with a long delay holds back shorter ones queued after it. With the default 30s ceiling this is acceptable. For long and varied delays, use one retry queue per delay band (`<queue>.retry.5s`, `<queue>.retry.1m`) picked from a lookup table.

## Conversion to broker.Message

| `broker.Message` | Source in `amqp091.Delivery` |
| --- | --- |
| `ID` | `MessageId` |
| `Key` | `RoutingKey` |
| `Body` | `Body` |
| `Headers` | Headers whose value is a `string` |
| `Attempt` | `x-attempt` as `int64`, `int32` or `int`, minimum 1 |
| `Timestamp` | `Timestamp` |

## Subscriber

```go
func (s *Subscriber) Subscribe(ctx context.Context, deliveries chan<- broker.Delivery) error {
	for {
		err := s.consume(ctx, deliveries)
		if ctx.Err() != nil {
			return nil
		}

		s.logger.Warn("amqp subscription interrupted",
			slog.String("queue", s.config.Queue),
			slog.String("error", err.Error()),
			slog.String("reconnect_in", s.config.ReconnectDelay.String()),
		)

		select {
		case <-ctx.Done():
			return nil
		case <-time.After(s.config.ReconnectDelay):
		}
	}
}
```

1. The subscriber holds one session behind a `sync.Mutex`. `session()` returns it while its connection and both channels are open and dials a new one only when there is none or any of them closed. A failed forward that finds the publish channel closed closes the session, so the subscriber reconnects instead of requeueing in a loop. `Ping` and `consume` share that session.
2. `consume` applies `Qos(Prefetch, 0, false)`, starts `Consume` with `autoAck=false` and forwards each delivery to the worker channel. If `Qos` or `Consume` fails, or the delivery stream closes because the connection dropped, it discards the session and returns, and `Subscribe` logs and redials after `AMQP_RECONNECT_DELAY`.
3. When the context is cancelled, `cancel` calls `Cancel(ConsumerTag, false)` and drains the stream, nacking with `requeue=true` every message the broker had already pushed but the worker never received, including one read while the worker channel was full. The session stays open.
4. Deliveries handed to the worker keep a reference to the session they came from, so they settle on it after `Subscribe` returned. The session closes only in `Close()`, called by `cmd` after `worker.Run` returns.

```go
func (s *Subscriber) cancel(current *session, stream <-chan amqp091.Delivery) error {
	err := current.consume.Cancel(s.config.ConsumerTag, false)

	for raw := range stream {
		_ = raw.Nack(false, true)
	}

	if err != nil && !errors.Is(err, amqp091.ErrClosed) {
		return fmt.Errorf("cancel consumer: %w", err)
	}

	return nil
}
```

`Ping` returns `nil` when a session is open, or when a new one dials and passes the topology preparation. The dial deadline is the earlier of `AMQP_CONNECT_TIMEOUT` and the caller's context deadline, so it honors the probe context while dialing and answers `ErrConnecting` at once when a reconnection already holds the session, so a readiness probe never queues behind a dial. In standby it is what keeps a connection ready for a takeover.

Set `Prefetch` equal to `WORKER_CONCURRENCY`. A larger prefetch only piles up unowned messages in the client.

## Publisher

Holds one session guarded by a `sync.Mutex`, opens it on the first publish, reuses it while open and drops it only when a failed publish leaves the session closed, so one caller's timeout never cuts the connection under the others. An unbound routing key fails with `ErrUnroutable`. `CC` and `BCC` in `Message.Headers` are dropped, so a caller cannot fan the message out to other queues. Without an exchange, it publishes through the default exchange straight to the queue. With an exchange, it uses `Message.Key` as the routing key, or the binding key (`AMQP_ROUTING_KEY`, else the queue name) when the key is empty. Messages are persistent with `Content-Type: application/json`, carry `Message.ID` as `MessageId`, and get the current time when `Timestamp` is zero. `Close()` closes the session.

## Variables

| Variable | Default | Use |
| --- | --- | --- |
| `AMQP_URL` | empty | `amqp://user:password@host:5672/vhost`. Required. Use `amqps://` outside local development. |
| `AMQP_QUEUE` | empty | Main queue. Required. `.retry` and `.dlq` derive from it. |
| `AMQP_EXCHANGE` | empty | Source exchange. Empty consumes from the queue only and publishes through the default exchange. |
| `AMQP_EXCHANGE_TYPE` | `topic` | `direct`, `fanout`, `topic` or `headers`. Checked only when `AMQP_EXCHANGE` is set. |
| `AMQP_ROUTING_KEY` | empty | Binding key of the queue on the exchange. Empty uses the queue name. |
| `AMQP_PREFETCH` | `4` | Positive. Equal to `WORKER_CONCURRENCY`. |
| `AMQP_HEARTBEAT` | `10s` | Positive. Dead connection detection. |
| `AMQP_RECONNECT_DELAY` | `5s` | Positive. Wait between reconnection attempts, and pause before the nack of a failed retry or dead-letter forward. |
| `AMQP_CONNECT_TIMEOUT` | `10s` | Positive. Limit for the TCP dial and the AMQP handshake of each new session, shortened by the caller's context deadline when that comes first. |
| `AMQP_DECLARE_TOPOLOGY` | `false` | See [topology ownership](#topology-ownership). `.env.example` sets `true` for local development. |

The consumer tag is `SERVICE_NAME`. `Validate()` returns `ErrInvalidConfig` when a required value is missing, the URL does not parse as an AMQP URI, a duration or the prefetch is not positive, or the exchange type is unknown. The error never contains the URL, which carries the password. See [transport security](../../../config/README.md#transport-security) for `amqps://`.
