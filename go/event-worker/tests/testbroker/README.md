# tests/testbroker

Transport contract suite. One function that every driver test calls with a factory, so all drivers prove the same behavior that [services/broker](../../services/broker/README.md#subscriber) promises.

```go
type Factory func(t *testing.T) (broker.Subscriber, broker.Publisher)

func RunContract(t *testing.T, newBroker Factory) {
	t.Run("ack_removes_message", func(t *testing.T) { testAck(t, newBroker) })
	t.Run("retry_redelivers_with_next_attempt", func(t *testing.T) { testRetry(t, newBroker) })
	t.Run("dead_letter_removes_message", func(t *testing.T) { testDeadLetter(t, newBroker) })
	t.Run("subscribe_returns_on_cancel", func(t *testing.T) { testCancel(t, newBroker) })
	t.Run("settle_after_subscribe_returns", func(t *testing.T) { testSettleAfterReturn(t, newBroker) })
	t.Run("body_and_headers_round_trip", func(t *testing.T) { testRoundTrip(t, newBroker) })
}
```

| Case | Proves |
| --- | --- |
| `ack_removes_message` | An acked message is not delivered again. |
| `retry_redelivers_with_next_attempt` | After `Retry`, the message returns with `Attempt` incremented, no sooner than the delay (or the transport's documented delay). |
| `dead_letter_removes_message` | After `DeadLetter`, the message is gone from the main source and present in the failure destination. |
| `subscribe_returns_on_cancel` | Cancelling the context makes `Subscribe` return `nil` without closing the channel. |
| `settle_after_subscribe_returns` | A delivery received before cancellation can still be acked after `Subscribe` returned. |
| `body_and_headers_round_trip` | `Body`, `Key` and string headers survive publish and receive unchanged. |

The memory driver runs this suite as a unit test. Each real driver runs it in its own integration folder, such as [tests/amqp](../amqp/README.md). Back to [tests](../README.md).
