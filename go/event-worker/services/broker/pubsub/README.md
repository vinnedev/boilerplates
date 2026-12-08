# services/broker/pubsub

Driver for Google Cloud Pub/Sub with streaming pull. The official client delivers messages through a callback and extends the ack deadline by itself, so the driver bridges that callback to the worker channel.

SDK: the official client `cloud.google.com/go/pubsub/v2` (v1, `cloud.google.com/go/pubsub`, is deprecated), with credentials from Application Default Credentials. Never key files inside the image, and no credential in `Config`.

| File | Responsibility |
| --- | --- |
| `config.go` | Project, subscription, topic, DLQ topic, flow control and `Validate()` with `ErrInvalidConfig`. |
| `connection.go` | Builds the client and the subscriber handle with `ReceiveSettings`. |
| `handoff.go` | Gate between the client callbacks and the worker channel, closed before `Subscribe` returns. |
| `subscriber.go` | `Receive` owned by the subscriber, the callback bridge, `Ping` and `Close`. |
| `delivery.go` | `Ack`, `Retry` and `DeadLetter` over the received message. |
| `publisher.go` | Publishing with an optional ordering key, waiting for each publish result. |

Back to [services/broker](../README.md#transport-semantics-map).

## Semantics

| Contract | Implementation |
| --- | --- |
| `Ack` | `msg.AckWithResult()`, waiting for the result (meaningful with exactly-once delivery). |
| `Retry(delay)` | `msg.NackWithResult()`. The `delay` argument is ignored: Pub/Sub cannot delay one message. The actual delay comes from the subscription retry policy (minimum and maximum backoff). Configure that policy with the same values as `RETRY_BASE_DELAY` and `RETRY_MAX_DELAY`. Without a retry policy the message comes back at once. |
| `DeadLetter(reason)` | Publishes the body and attributes to the DLQ topic with `dead_letter_reason` (truncated to 1024 bytes), `original_subscription`, `original_message_id` and `failed_at`, waits for the server to confirm the publish and only then calls `msg.AckWithResult()`. If the publish fails, it calls `msg.NackWithResult()` and returns the publish error joined with any nack error. |
| `Attempt` | `msg.DeliveryAttempt`, populated only when the subscription has a dead letter policy. Without it, 1, so `RETRY_MAX_ATTEMPTS` is never reached and only permanent errors are dead-lettered. `Subscribe` logs a warning when the policy is missing. |
| `ID` | `msg.ID`, assigned by the server. |
| `Key` | `msg.OrderingKey`. |
| `Timestamp` | `msg.PublishTime`. |
| `Headers` | `msg.Attributes`. |

Enable a dead letter policy on the subscription with `max_delivery_attempts` greater than `RETRY_MAX_ATTEMPTS`. That makes `DeliveryAttempt` available and covers a process that dies before calling `DeadLetter`. The driver still publishes to `PUBSUB_DLQ_TOPIC` itself, so the reason travels with the message; the policy topic and `PUBSUB_DLQ_TOPIC` are usually the same.

A settled message is never lost: when the DLQ publish cannot be confirmed the original is nacked and redelivered, so the DLQ may receive a duplicate but never misses a message.

## Receiving

The client documentation requires `Ack` and `Nack` to happen inside the `Receive` callback, otherwise `MaxOutstandingMessages` is not respected and messages can be orphaned on shutdown. The bridge keeps that rule while the worker settles from its own goroutines:

1. The callback wraps the message in a delivery and offers it to the worker channel through a gate. If `Subscribe` is stopping, the callback nacks the message and returns.
2. After the handoff, the callback blocks until the delivery is settled (`Ack`, `Retry` or `DeadLetter` call `Ack` or `Nack` once, guarded by `sync.Once`) or until `Close`. So the client counts the message as outstanding for exactly as long as the worker holds it, and lease extension stays active.
3. `Receive` runs in a goroutine owned by the subscriber (a `sync.WaitGroup` waited by `Close`), with a context derived from `context.WithoutCancel`. When the `Subscribe` context is cancelled, `Subscribe` cancels `Receive`, closes the gate (no callback can send on the channel afterwards, so the worker may close it) and returns `nil`. `Receive` keeps draining in the background with `ShutdownBehaviorWaitForProcessing`, so deliveries already handed to the worker can still be acked or nacked.
4. `Close` releases (nacks) every delivery that is still unsettled, waits for `Receive` to finish, stops the DLQ publisher and closes the client. A later `Ack` on a released delivery returns `ErrAlreadySettled`.
5. `ReceiveSettings.MaxOutstandingMessages` (`PUBSUB_MAX_OUTSTANDING_MESSAGES`, default `WORKER_CONCURRENCY`) with one stream limits what the client hands out; together with the unbuffered channel at most that many messages are held by the process.
6. The client extends the ack deadline while a message is unacknowledged, up to `MaxExtension`. Set `PUBSUB_MAX_EXTENSION` above `WORKER_HANDLER_TIMEOUT + WORKER_SETTLE_TIMEOUT`.
7. The client retries transient stream errors by itself. When `Receive` returns a non-retryable error (missing subscription, permission denied), `Subscribe` logs it and starts again after `PUBSUB_RECEIVE_RETRY_DELAY`.
8. Ordering by ordering key requires `enable_message_ordering` on the subscription and the same `Key` on the publisher, which enables `EnableMessageOrdering` and resumes a key after a failed publish.

`Ping` calls `GetSubscription` with the request context, so readiness fails when the subscription is missing or unreachable.

## Permissions

| Resource | Role |
| --- | --- |
| Subscription | `roles/pubsub.subscriber` to pull, ack and nack, plus `roles/pubsub.viewer` (or `pubsub.subscriptions.get`) for `Ping` and the startup inspection. |
| DLQ topic | `roles/pubsub.publisher`. |
| Publisher topic | `roles/pubsub.publisher`, only where `Publisher` is used. |

## Variables

| Variable | Default | Use |
| --- | --- | --- |
| `PUBSUB_PROJECT_ID` | empty | GCP project. Required. |
| `PUBSUB_SUBSCRIPTION` | empty | Consumed subscription, as an ID or `projects/<p>/subscriptions/<s>`. Required. |
| `PUBSUB_TOPIC` | empty | Topic used by `Publisher`. Required only to publish. |
| `PUBSUB_DLQ_TOPIC` | empty | Failure topic, as an ID or full name. Required. |
| `PUBSUB_MAX_OUTSTANDING_MESSAGES` | `WORKER_CONCURRENCY` | Messages held by the process at once. |
| `PUBSUB_MAX_EXTENSION` | `10m` | Longest ack deadline extension per message. |
| `PUBSUB_RECEIVE_RETRY_DELAY` | `5s` | Wait before starting `Receive` again after a non-retryable error. |
| `PUBSUB_EMULATOR_HOST` | empty | Read by the official client to target the local emulator without TLS or credentials. Never set it in deployed environments. |

## Local development

`docker compose -f docker-compose.pubsub.yml up -d` starts the official emulator on `127.0.0.1:8085` and a one-shot `pubsub-init` service that creates the `events` topic, the `events-dlq` topic, the `events-worker` subscription (retry policy 1s to 30s, dead letter policy with 10 attempts) and an `events-dlq-reader` subscription, matching `.env.example`.

For integration tests, see [tests/pubsub](../../../tests/pubsub/README.md) and [tests](../../../tests/README.md#integration).
