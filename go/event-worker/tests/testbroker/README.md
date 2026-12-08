# tests/testbroker

Transport contract suite. One function that every driver test calls with a factory, so all drivers prove the same behavior that [services/broker](../../services/broker/README.md#subscriber) promises.

```go
type Factory func(t *testing.T) (broker.Subscriber, broker.Publisher)

type Suite struct {
	New        Factory
	RetryDelay time.Duration
	Timeout    time.Duration
}

func Run(t *testing.T, suite Suite)
```

`New` returns a subscriber and a publisher on a fresh queue, topic or subscription, and registers its own cleanup. `RetryDelay` is the delay the suite asks for and the minimum it accepts before the redelivery. `Timeout` is how long the suite waits for one delivery, 15 seconds by default.

| Case | Proves |
| --- | --- |
| `ack_removes_message` | After `Ack`, the next delivery is the next published message, not the acked one. |
| `retry_redelivers_with_next_attempt` | After `Retry`, the same body returns with `Attempt` 2, no sooner than `RetryDelay`. |
| `dead_letter_removes_message` | After `DeadLetter`, the next delivery is the next published message. Each driver test checks its own failure destination. |
| `subscribe_returns_on_cancel` | Cancelling the context makes `Subscribe` return `nil` without closing the channel. |
| `settle_after_subscribe_returns` | A delivery received before cancellation can still be acked after `Subscribe` returned. |
| `body_and_headers_round_trip` | `Body` and the `traceparent` header survive publish and receive unchanged. |

`Key` is not part of the suite because transports give it different meanings (routing key, partition key, message group). Each driver test covers its own.

The [memory driver](../../services/broker/memory/README.md) runs this suite as a unit test in `tests/memory`. Each real driver runs it in its own integration folder, such as [tests/amqp](../amqp/README.md). Back to [tests](../README.md).
