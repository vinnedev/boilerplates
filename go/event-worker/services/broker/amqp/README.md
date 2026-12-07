# services/broker/amqp

Reference driver for AMQP 0.9.1, compatible with RabbitMQ and LavinMQ. It generalizes `services/lavinmq` from `sync-service`: the same topology of main queue, `.retry` and `.dlq`, now behind the [services/broker](../README.md) contract.

SDK: `github.com/rabbitmq/amqp091-go`, imported as `amqp091` so it does not collide with the package name ([import renaming](https://google.github.io/styleguide/go/decisions#import-renaming)).

| File | Responsibility |
| --- | --- |
| `config.go` | `Config`, `DefaultConfig()`, `Validate()` and the derived names `RetryQueue()` and `DeadLetterQueue()`. Valid exchange types in a `map`. |
| `connection.go` | `session`: connection, consume channel and publish channel in confirm mode. `publishConfirmed` publishes and waits for the broker confirm. |
| `topology.go` | Passive preflight of the queues, or their declaration with the exchange and binding, depending on [topology ownership](#topology-ownership). |
| `subscriber.go` | `Subscriber`: reconnect loop, `basic.qos`, `basic.consume` and cancellation on shutdown. |
| `delivery.go` | `broker.Delivery` implementation and the conversion from `amqp091.Delivery` to `broker.Message`. |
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
| `false` (default) | Preflight with `QueueDeclarePassive` for the three queues when a session opens. A missing queue fails the session with a clear error and the subscriber keeps retrying. | Shared and production brokers, where infrastructure code owns queues, policies and permissions. `sync-service` moved to this mode. |
| `true` | Declares the queues, the optional exchange and the binding with the arguments above. | Local development and integration tests. |

Declaring with different arguments than an existing queue fails with `PRECONDITION_FAILED`, which is one more reason to leave declaration to infrastructure outside development.

## Retry and DeadLetter

1. `Retry(delay)` copies body, properties and headers, sets `x-attempt = Attempt + 1`, sets `Expiration` to the delay in milliseconds and publishes to `<queue>.retry` through the default exchange. After the confirm, it acks the original.
2. `DeadLetter(reason)` sets `x-dead-letter-reason`, `x-original-queue` and `x-failed-at`, publishes to `<queue>.dlq` and, after the confirm, acks the original.
3. If the publish or the confirm fails, it nacks the original with `requeue=true` and returns the error.

```go
func (d *delivery) forward(ctx context.Context, queue string, publishing amqp091.Publishing) error {
	if err := d.session.publishConfirmed(ctx, "", queue, publishing); err != nil {
		_ = d.raw.Nack(false, true)

		return err
	}

	return d.Ack(ctx)
}
```

```go
func (s *session) publishConfirmed(ctx context.Context, exchange, key string, publishing amqp091.Publishing) error {
	confirmation, err := s.publish.PublishWithDeferredConfirmWithContext(ctx, exchange, key, false, false, publishing)
	if err != nil {
		return fmt.Errorf("publish to %q/%q: %w", exchange, key, err)
	}

	acked, err := confirmation.WaitContext(ctx)
	if err != nil {
		return fmt.Errorf("await confirm for %q/%q: %w", exchange, key, err)
	}

	if !acked {
		return fmt.Errorf("%w: %q/%q", ErrNotConfirmed, exchange, key)
	}

	return nil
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
		)

		select {
		case <-ctx.Done():
			return nil
		case <-time.After(s.config.ReconnectDelay):
		}
	}
}
```

`consume` opens a new session, replaces and closes the previous one, applies `Qos(Prefetch, 0, false)`, starts `Consume` with `autoAck=false` and forwards deliveries to the worker channel. When the context is cancelled, it calls `Cancel(ConsumerTag, false)` and returns without closing the session. A delivery read but not forwarded gets `Nack(requeue=true)`. The session closes only in `Close()`, called by `cmd` after `worker.Run` returns.

Set `Prefetch` equal to `WORKER_CONCURRENCY`. A larger prefetch only piles up unowned messages in the client.

## Publisher

Holds one session guarded by a `sync.Mutex`, opens it on the first publish and drops it after any failure so the next call redials. Without an exchange, it publishes through the default exchange straight to the queue. With an exchange, it uses `Message.Key` as the routing key, or `AMQP_ROUTING_KEY` when the key is empty.

## Variables

| Variable | Default | Use |
| --- | --- | --- |
| `AMQP_URL` | empty | `amqp://user:password@host:5672/vhost`. Required. Use `amqps://` outside local development. |
| `AMQP_QUEUE` | empty | Main queue. Required. `.retry` and `.dlq` derive from it. |
| `AMQP_EXCHANGE` | empty | Source exchange. Empty consumes from the queue only. |
| `AMQP_EXCHANGE_TYPE` | `topic` | `direct`, `fanout`, `topic` or `headers`. |
| `AMQP_ROUTING_KEY` | queue name | Binding key of the queue on the exchange. |
| `AMQP_PREFETCH` | `4` | Equal to `WORKER_CONCURRENCY`. |
| `AMQP_HEARTBEAT` | `10s` | Dead connection detection. |
| `AMQP_RECONNECT_DELAY` | `5s` | Wait between reconnection attempts. |
| `AMQP_DECLARE_TOPOLOGY` | `false` | See [topology ownership](#topology-ownership). |
