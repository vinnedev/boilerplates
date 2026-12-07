# services/broker/memory

In-memory driver implementing `Subscriber`, `Publisher` and `Delivery` without a network. It tests the worker, the router and the domains end to end in milliseconds, and can run the service locally without a broker when that helps. It never ships to production and is not part of the `cmd` driver registry.

It is a fake that honors the real contract, not a mock: the worker under test runs unchanged against it, in line with [use real transports](https://google.github.io/styleguide/go/best-practices#use-real-transports).

| File | Responsibility |
| --- | --- |
| `broker.go` | `Broker` with a buffered channel queue, `Publish`, `Subscribe`, and the `Acked()` and `DeadLetters()` lists for test checks. |

Back to [services/broker](../README.md). Used by [tests/broker](../../../tests/broker/README.md) and by the contract suite in [tests/testbroker](../../../tests/testbroker/README.md).

## Semantics

| Contract | Behavior |
| --- | --- |
| `Publish` | Assigns a sequential `ID` when empty, a minimum `Attempt` of 1 and a `Timestamp` when empty, and enqueues while honoring the context. |
| `Subscribe` | Reads from the queue and sends to the worker channel until the context is cancelled. |
| `Ack` | Records the message in `Acked()`. |
| `Retry(delay)` | Re-enqueues a copy with `Attempt + 1` after `delay`, using `time.AfterFunc`. |
| `DeadLetter(reason)` | Records the message and the reason in `DeadLetters()`. |

Every access to the lists goes through a `sync.Mutex`, and the getters return copies, so tests run cleanly under `-race`.

```go
func (d *delivery) Retry(_ context.Context, delay time.Duration) error {
	next := d.message
	next.Attempt++

	time.AfterFunc(delay, func() {
		d.broker.queue <- next
	})

	return nil
}
```

In tests, set `RETRY_BASE_DELAY` and `RETRY_MAX_DELAY` to milliseconds so retry scenarios finish quickly.
