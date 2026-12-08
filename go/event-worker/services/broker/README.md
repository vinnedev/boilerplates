# services/broker

Transport-agnostic messaging contract and the worker that runs it. Nothing here imports a transport SDK or a domain package. Drivers implement the interfaces of this package, and domains enter only as a `Route` registered by `cmd`.

| File | Responsibility |
| --- | --- |
| `broker.go` | `Message` and `Handler` types, `Delivery`, `Subscriber` and `Publisher` interfaces. |
| `errors.go` | Sentinels, the `permanentError` type whose `Is` reports `ErrPermanent`, and the `Classifier` type. |
| `retry.go` | `RetryPolicy` with exponential backoff and jitter. |
| `router.go` | `Envelope`, `Route`, `Router`, `JSONRoute`, `EnvelopeRoute` and `Encode`. |
| `worker.go` | `Worker`: bounded concurrency, timeouts, panic recovery, the settle decision and one log line per message. |
| `config.go` | `WorkerConfig`, `DefaultWorkerConfig()` and `Validate()`, with the `RetryPolicy` defaults from `retry.go`. |

Subpackages: [amqp](amqp/README.md), [kafka](kafka/README.md), [sqs](sqs/README.md), [pubsub](pubsub/README.md), [push](push/README.md) and [memory](memory/README.md). Back to [services](../README.md) or to the [base README](../../README.md).

## broker.go

```go
type Message struct {
	ID        string
	Key       string
	Body      []byte
	Headers   map[string]string
	Attempt   int
	Timestamp time.Time
}

type Handler func(ctx context.Context, message Message) error

type Delivery interface {
	Message() Message
	Ack(ctx context.Context) error
	Retry(ctx context.Context, delay time.Duration) error
	DeadLetter(ctx context.Context, reason string) error
}

type Subscriber interface {
	Subscribe(ctx context.Context, deliveries chan<- Delivery) error
}

type Publisher interface {
	Publish(ctx context.Context, message Message) error
}
```

These interfaces live with the producer because the package exists to define a protocol that several implementations follow. That is the "interface is the product" case of [interface ownership](https://google.github.io/styleguide/go/best-practices#interface-ownership-and-visibility). Each interface stays small, and drivers return concrete types from their constructors.

| Field | Meaning on every transport |
| --- | --- |
| `ID` | Transport identifier (message id, offset, receipt). For logs, not for idempotency. |
| `Key` | Ordering or routing key: routing key, partition key, `MessageGroupId`, ordering key. |
| `Body` | Bytes of the [envelope](#router-and-envelope). |
| `Headers` | Text metadata. `traceparent` propagates the trace across services. |
| `Attempt` | Delivery number, starting at 1. Each driver reads it from wherever the transport offers it. |

### Subscriber

`Subscribe` blocks until the context is cancelled or a fatal error happens, sending each `Delivery` to the channel it receives. The send-only channel type lets the compiler enforce ownership ([channel direction](https://google.github.io/styleguide/go/best-practices#channel-direction)). Every driver honors this contract:

1. Reconnect on transient failures with a configurable delay, without returning an error.
2. Return `nil` once the context is cancelled, after it stops receiving.
3. Never close the channel: the worker closes it.
4. Keep the connection open after returning, until `Close()`, so in-flight deliveries can still settle.
5. Fetch no more than the worker can process (prefetch, batch size, flow control).

Besides `Subscribe`, every driver exposes two methods that `cmd` requires through its `subscriber` interface in [cmd/drivers.go](../../cmd/README.md#driversgo):

| Method | Contract |
| --- | --- |
| `Ping(ctx) error` | Reports whether the transport can deliver now. The readiness route calls it at most once every 2 seconds and shares the result between probes. |
| `Close() error` | Releases the connection after `worker.Run` returned and every delivery settled. Safe to call when nothing was opened. |

### Delivery

| Method | Required effect |
| --- | --- |
| `Ack` | The broker no longer delivers this message. |
| `Retry(delay)` | The message comes back after at least `delay`, with `Attempt + 1`. When the transport cannot delay a single message, the driver documents what happens instead. |
| `DeadLetter(reason)` | The message goes to the failure destination with the reason, and only then is the original acknowledged. |

If `Retry` or `DeadLetter` cannot confirm the destination, the driver returns the message to the broker without acknowledging it and returns the error. Losing a message is never acceptable, and redelivering is safe because handlers are idempotent.

## errors.go

```go
var (
	ErrPermanent     = errors.New("permanent failure")
	ErrHandlerPanic  = errors.New("handler panic")
	ErrInvalidConfig = errors.New("invalid worker config")
)

var (
	ErrMalformedEnvelope error = permanentError("malformed envelope")
	ErrUnknownType       error = permanentError("unknown message type")
	ErrInvalidPayload    error = permanentError("invalid payload")
)

type Classifier func(error) bool

type permanentError string

func (e permanentError) Error() string {
	return string(e)
}

func (e permanentError) Is(target error) bool {
	return target == ErrPermanent
}
```

The router sentinels are values of a small error type whose `Is` method reports `ErrPermanent`, so `errors.Is(ErrUnknownType, ErrPermanent)` is true while each sentinel keeps a short message of its own. A new permanent sentinel of this package is one more `permanentError` value.

Errors carry structure so callers use `errors.Is` instead of matching strings ([error structure](https://google.github.io/styleguide/go/best-practices#error-structure)). When wrapping a sentinel with a cause, the sentinel goes first, `fmt.Errorf("%w: %w", ErrMalformedEnvelope, err)`, as in [sentinel error placement](https://google.github.io/styleguide/go/best-practices#sentinel-error-placement).

Each domain exports `IsPermanent(error) bool` built on its own sentinels, and `cmd` passes it to the worker as a `Classifier`. The domain never imports this package.

## retry.go

```go
type RetryPolicy struct {
	MaxAttempts int
	BaseDelay   time.Duration
	MaxDelay    time.Duration
}

func (p RetryPolicy) Exhausted(attempt int) bool {
	return attempt >= p.MaxAttempts
}

func (p RetryPolicy) Delay(attempt int) time.Duration {
	delay := p.BaseDelay

	for step := 1; step < attempt && delay < p.MaxDelay; step++ {
		delay *= 2
	}

	delay = min(delay, p.MaxDelay)
	half := delay / 2

	if half <= 0 {
		return delay
	}

	return half + rand.N(half+1)
}
```

The delay doubles on every attempt up to the ceiling, and half of it is random (`math/rand/v2`) so replicas do not retry in lockstep. `math/rand` is fine here because the value is not a secret, see [crypto/rand](https://google.github.io/styleguide/go/decisions#cryptorand). With the defaults, the second, third and fourth deliveries wait between half and all of 1s, 2s and 4s, and a failure on the fourth delivery goes to the dead-letter destination.

## Router and envelope

Every message body is a JSON envelope. It works the same on every transport because it depends on no broker headers or attributes.

```json
{
  "id": "0b6c7d0e-8f8e-4f0a-9d1e-6f8f3b8d2a11",
  "type": "item.synced",
  "occurred_at": "2026-12-07T18:30:00Z",
  "data": { "id": "sku-1", "name": "Mug", "price_cents": 4990, "updated_at": "2026-12-07T18:29:58Z" }
}
```

| Field | Rule |
| --- | --- |
| `id` | UUID generated by the producer and stable across redeliveries. Key of the inbox pattern. |
| `type` | `<domain>.<past-tense fact>`, such as `item.synced` or `user.created`. An incompatible change in `data` creates `item.synced.v2`, and both routes live side by side until the producer migrates. |
| `occurred_at` | RFC 3339 in UTC, when the fact happened at the source. |
| `data` | Type payload, decoded by the domain DTO. Unknown fields are ignored to allow compatible evolution. |

```go
type Envelope struct {
	ID         string          `json:"id"`
	Type       string          `json:"type"`
	OccurredAt time.Time       `json:"occurred_at"`
	Data       json.RawMessage `json:"data"`
}

type Route func(ctx context.Context, envelope Envelope) error

func (r *Router) Handle(ctx context.Context, message Message) error {
	var envelope Envelope

	if err := json.Unmarshal(message.Body, &envelope); err != nil {
		return fmt.Errorf("%w: %w", ErrMalformedEnvelope, err)
	}

	route, ok := r.routes[envelope.Type]
	if !ok {
		return fmt.Errorf("%w: %.64q", ErrUnknownType, envelope.Type)
	}

	return route(ctx, envelope)
}

func JSONRoute[T any](handle func(ctx context.Context, payload T) error) Route {
	return EnvelopeRoute(func(ctx context.Context, _ Envelope, payload T) error {
		return handle(ctx, payload)
	})
}

func EnvelopeRoute[T any](handle func(ctx context.Context, envelope Envelope, payload T) error) Route {
	return func(ctx context.Context, envelope Envelope) error {
		var payload T

		if err := json.Unmarshal(envelope.Data, &payload); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidPayload, err)
		}

		return handle(ctx, envelope, payload)
	}
}
```

A `Route` receives the whole decoded `Envelope`. `JSONRoute` binds a service method with the signature `func(context.Context, <DTO>) error` directly to a message type, so `cmd` writes no adapter function per type. The type parameter removes one identical adapter per message type, which is the kind of real need the [generics](https://google.github.io/styleguide/go/decisions#generics) decision asks for.

`EnvelopeRoute` is for a domain that also needs the envelope, such as its `id` for the inbox pattern: the handler signature is `func(context.Context, Envelope, <DTO>) error`, and `Message` stays unchanged.

An envelope that is not valid JSON, or whose `occurred_at` is not RFC 3339, fails with `ErrMalformedEnvelope`. A missing or unregistered `type` fails with `ErrUnknownType`, quoting at most 64 characters of it. Both are permanent, as is `ErrInvalidPayload`.

`Encode(messageType, data)` builds the body a producer or a test publishes: it marshals `data`, wraps it in an envelope with a random version 4 UUID as `id` and the current UTC time as `occurred_at`, and returns the JSON bytes.

```go
body, err := broker.Encode(item.MessageTypeSynced, item.SyncMessage{ID: "sku-1", Name: "Mug", PriceCents: 4990, UpdatedAt: updatedAt})
```

## Worker

```go
func (w *Worker) Run(ctx context.Context) error {
	deliveries := make(chan Delivery)
	group, groupCtx := errgroup.WithContext(ctx)
	settleCtx := context.WithoutCancel(ctx)

	group.Go(func() error {
		defer close(deliveries)

		if err := w.subscriber.Subscribe(groupCtx, deliveries); err != nil {
			return fmt.Errorf("subscribe: %w", err)
		}

		return nil
	})

	for range w.config.Concurrency {
		group.Go(func() error {
			for delivery := range deliveries {
				w.process(settleCtx, delivery)
			}

			return nil
		})
	}

	return group.Wait()
}
```

1. The unbuffered channel makes the driver wait while every worker is busy, which caps memory at `Concurrency` messages.
2. `context.WithoutCancel` keeps in-flight processing alive after `SIGTERM`, while the handler and settle timeouts still apply.
3. The handler runs under `context.WithTimeout(ctx, HandlerTimeout)` and a `recover` that turns a panic into `ErrHandlerPanic`, treated as a transient failure.
4. Every goroutine belongs to the `errgroup` and ends when the channel closes, so its lifetime is obvious ([goroutine lifetimes](https://google.github.io/styleguide/go/decisions#goroutine-lifetimes)).
5. A fatal `Subscribe` error ends `Run` with `subscribe: <cause>`, after the workers finish what they already received.
6. One log line per message with `message_id`, `attempt`, `outcome`, `duration_ms` and, when present, `error`, capped like the dead-letter reason. Never the body: `sync-service` moved from logging payloads with emojis to `event=<name> result=<outcome>` lines, and this base keeps that discipline as structured fields. Handlers return errors and never log them, so each failure is logged once ([logging errors](https://google.github.io/styleguide/go/best-practices#logging-errors)).

| Log message | Level | When |
| --- | --- | --- |
| `message processed` | `info` | Outcome `acked` or `retried`. |
| `message dead-lettered` | `error` | Outcome `dead_lettered`. |
| `message settlement failed` | `error` | `Ack`, `Retry` or `DeadLetter` returned an error. Adds `settle_error`. |

| Field | Content |
| --- | --- |
| `message_id` | `Message.ID` of the transport. |
| `attempt` | `Message.Attempt`. |
| `outcome` | `acked`, `retried` or `dead_lettered`. |
| `duration_ms` | Handler and settlement time in milliseconds. |
| `error` | Handler error text, when there is one, through `reason`: at most 512 bytes. |
| `settle_error` | Settlement error text, through `reason`: at most 512 bytes. |

### Settle decision

| Handler result | Condition | Action | `outcome` |
| --- | --- | --- | --- |
| `nil` | always | `Ack` | `acked` |
| error | `errors.Is(err, ErrPermanent)` or any `Classifier` returns `true` | `DeadLetter(reason(err.Error()))` | `dead_lettered` |
| error | `Retry.Exhausted(message.Attempt)` | `DeadLetter(reason("retries exhausted: " + err.Error()))` | `dead_lettered` |
| error | anything else, including timeout and panic | `Retry(Retry.Delay(message.Attempt))` | `retried` |

`reason` caps the dead-letter reason at 512 bytes and drops a multi-byte character cut in half, so a long wrapped error never produces an oversized header. The `error` and `settle_error` log attributes go through the same cap, so an error that quotes a large payload cannot flood the logs. Settlement runs under `context.WithTimeout(ctx, SettleTimeout)`.

Logical success (duplicate, stale version) never reaches this table as an error: the domain service turns it into `nil`, as shown in [item/service.go](../item/README.md#servicego).

### Metrics

When the service exports metrics, the worker is the only place that records them: `messages_processed_total{type,outcome}`, `message_processing_seconds{type}` (histogram) and `messages_in_flight`. A driver adds only what it owns, such as reconnections.

## config.go

```go
type WorkerConfig struct {
	Concurrency    int
	HandlerTimeout time.Duration
	SettleTimeout  time.Duration
	Retry          RetryPolicy
}
```

`DefaultWorkerConfig()` reads `WORKER_CONCURRENCY` (default `4`), `WORKER_HANDLER_TIMEOUT` (`30s`), `WORKER_SETTLE_TIMEOUT` (`10s`), `RETRY_MAX_ATTEMPTS` (`4`), `RETRY_BASE_DELAY` (`1s`) and `RETRY_MAX_DELAY` (`30s`), described in [config](../../config/README.md#variables). The retry defaults come from `DefaultRetryPolicy()`. A malformed value is an error. `Validate()`, called by `NewWorker`, requires positive concurrency and timeouts, `MaxAttempts >= 1`, a positive `BaseDelay` and `MaxDelay >= BaseDelay`, and wraps `ErrInvalidConfig`.

`cmd` sets the shutdown grace of the HTTP server to `HandlerTimeout + SettleTimeout`, the longest time one in-flight message can still take.

## Transport semantics map

Every column describes the driver code in this template. Each driver README holds the details and the limits.

| Operation | [AMQP](amqp/README.md) | [Kafka](kafka/README.md) | [SQS](sqs/README.md) | [Pub/Sub](pubsub/README.md) | [Push](push/README.md) |
| --- | --- | --- | --- | --- | --- |
| `Ack` | `basic.ack` | Mark the offset, committing only up to the lowest unfinished offset | `DeleteMessage` | `msg.AckWithResult()`, waiting for the result | `202` response |
| `Retry(delay)` | Mandatory publish to `<queue>.retry` with an expiration, then ack the original | Produce to `<topic>.retry` with `x-not-before`, then mark the original | `ChangeMessageVisibility` with the delay in whole seconds | `msg.NackWithResult()`. The delay is ignored: the subscription retry policy sets it | `503` with `Retry-After` |
| `DeadLetter` | Mandatory publish to `<queue>.dlq` with confirms, then ack the original | Produce to `<topic>.dlq`, then mark the original | `SendMessage` to the DLQ, then `DeleteMessage` | Publish to the DLQ topic, wait for the result, then ack | `422`, and the bridge dead-letters |
| Unconfirmed `Retry` or `DeadLetter` | Pause `AMQP_RECONNECT_DELAY`, then nack with requeue | Offset stays unfinished, the record is handed out again after `KAFKA_RECONNECT_DELAY` | Visibility set to `SQS_DEAD_LETTER_BACKOFF` | Nack | Not applicable: the bridge owns it |
| `Attempt` | `x-attempt` header | `x-attempt` header of a retry topic record, 1 on the main topic | `ApproximateReceiveCount` attribute | `msg.DeliveryAttempt`, only with a dead letter policy on the subscription, otherwise 1 | `X-Attempt` header set by the bridge |
| Fetch limit | `basic.qos` prefetch | `KAFKA_MAX_IN_FLIGHT` slots | `MaxNumberOfMessages` up to 10 and up to `WORKER_CONCURRENCY`, 1 on FIFO | `ReceiveSettings.MaxOutstandingMessages` | Request waits up to `PUSH_WAIT_TIMEOUT` for a free worker, then `503` |
| Ordering | Per queue, with a single consumer | Per partition, one in-flight message per key | Per `MessageGroupId` in FIFO queues | Per ordering key, with ordering enabled on the subscription | Whatever the bridge guarantees |
