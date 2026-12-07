# services/broker/pubsub

Driver for Google Cloud Pub/Sub. The official client delivers messages through a callback and extends the ack deadline by itself, so the driver bridges that callback to the worker channel.

SDK: the official client `cloud.google.com/go/pubsub`, with credentials from Application Default Credentials. Never key files inside the image.

| File | Responsibility |
| --- | --- |
| `config.go` | Project, subscription, DLQ topic and flow control. |
| `connection.go` | Builds the client and the subscription handle with `ReceiveSettings`. |
| `subscriber.go` | Blocking `Receive` whose callback sends the delivery to the worker channel. |
| `delivery.go` | `Ack`, `Retry` and `DeadLetter` over the received message. |
| `publisher.go` | Publishing with an optional ordering key, waiting for each publish result. |

Back to [services/broker](../README.md#transport-semantics-map).

## Semantics

| Contract | Implementation |
| --- | --- |
| `Ack` | `msg.Ack()`. |
| `Retry(delay)` | `msg.Nack()`. The actual delay comes from the subscription retry policy (minimum and maximum backoff), not from the argument. Configure that policy with the same values as `RETRY_BASE_DELAY` and `RETRY_MAX_DELAY`. |
| `DeadLetter(reason)` | Publishes to the DLQ topic with attributes `dead_letter_reason` and `original_subscription`, waits for the result and calls `msg.Ack()`. If the publish fails, `msg.Nack()`. |
| `Attempt` | `msg.DeliveryAttempt`, populated only when the subscription has a dead letter policy. Without it, assume 1. |
| `ID` | `msg.ID`. |
| `Key` | `msg.OrderingKey`. |

Enable a dead letter policy on the subscription with `max_delivery_attempts` greater than `RETRY_MAX_ATTEMPTS`. That makes `DeliveryAttempt` available and covers a process that dies before calling `DeadLetter`.

## Receiving

```go
func (s *Subscriber) Subscribe(ctx context.Context, deliveries chan<- broker.Delivery) error {
	err := s.subscription.Receive(ctx, func(receiveCtx context.Context, msg *pubsub.Message) {
		select {
		case deliveries <- newDelivery(s.config, s.dlq, msg):
		case <-receiveCtx.Done():
			msg.Nack()
		}
	})
	if err != nil && ctx.Err() == nil {
		return fmt.Errorf("receive %s: %w", s.config.Subscription, err)
	}

	return nil
}
```

1. `ReceiveSettings.MaxOutstandingMessages` equal to `WORKER_CONCURRENCY` limits what the client pulls.
2. The client extends the ack deadline while a message is unacknowledged. Set `MaxExtension` above `WORKER_HANDLER_TIMEOUT + WORKER_SETTLE_TIMEOUT`.
3. `Receive` returns once the context is cancelled. Unacknowledged messages go back to the broker.
4. Ordering by ordering key requires `enable_message_ordering` on the subscription and the same `Key` on the publisher.

## Variables

| Variable | Default | Use |
| --- | --- | --- |
| `PUBSUB_PROJECT_ID` | empty | GCP project. Required. |
| `PUBSUB_SUBSCRIPTION` | empty | Consumed subscription. Required. |
| `PUBSUB_DLQ_TOPIC` | empty | Failure topic. Required. |
| `PUBSUB_EMULATOR_HOST` | empty | Read by the official client to target the local emulator. |

For integration tests, run the Pub/Sub emulator from the Google Cloud SDK in a container, as described in [tests](../../../tests/README.md#integration).
