# services/broker/memory

In-memory driver implementing `Subscriber`, `Publisher` and `Delivery` without a network. It tests the worker, the router and the domains end to end in milliseconds. It never ships to production and is not part of the `cmd` driver registry.

It is a fake that honors the real contract, not a mock: the worker under test runs unchanged against it, in line with [use real transports](https://google.github.io/styleguide/go/best-practices#use-real-transports).

| File | Responsibility |
| --- | --- |
| `broker.go` | `Broker` with a buffered channel queue, `Publish`, `Subscribe`, `Ping`, `Close`, and the `Acked()` and `DeadLetters()` lists for test checks. |

Back to [services/broker](../README.md). Used by [tests/broker](../../../tests/broker/README.md), [tests/item](../../../tests/item/README.md) and by the contract suite in [tests/testbroker](../../../tests/testbroker/README.md).

## Semantics

| Contract | Behavior |
| --- | --- |
| `Publish` | Assigns a sequential `ID` when empty, a minimum `Attempt` of 1 and a `Timestamp` when empty, copies body and headers, and enqueues while honoring the context. |
| `Subscribe` | Reads from the queue and sends to the worker channel until the context is cancelled. A message read but not handed over goes back to the queue. |
| `Ack` | Records the message in `Acked()`. |
| `Retry(delay)` | Re-enqueues a copy with `Attempt + 1` after `delay`, using `time.AfterFunc`. |
| `DeadLetter(reason)` | Records the message and the reason in `DeadLetters()`. |
| `Close` | Releases every pending `Publish` and retry, so no goroutine outlives the test. |

Every access to the lists goes through a `sync.Mutex`, and the getters return copies, so tests run cleanly under `-race`.

```go
func (d *delivery) Retry(_ context.Context, delay time.Duration) error {
	next := d.message
	next.Attempt++

	time.AfterFunc(delay, func() { d.broker.requeue(next) })

	return nil
}
```

In tests, set the retry delays of the worker to milliseconds so retry scenarios finish quickly, and register `t.Cleanup` with `Close`.
