# tests/broker

Unit tests of `services/broker`: retry policy, router and worker. They run against the [memory driver](../../services/broker/memory/README.md), with no containers.

| File | Covers |
| --- | --- |
| `retry_test.go` | `Delay` stays within `[delay/2, delay]` per attempt and never exceeds `MaxDelay`. `Exhausted` at the boundary. |
| `router_test.go` | Routing by `type`, `ErrMalformedEnvelope`, `ErrUnknownType`, `ErrInvalidPayload`, and `JSONRoute` decoding into the DTO. |
| `worker_test.go` | Every row of the [settle decision](../../services/broker/README.md#settle-decision), panic recovery, handler timeout and graceful shutdown. |
| `config_test.go` | `Validate` for each invalid field and defaults from `DefaultWorkerConfig` with `t.Setenv`. |

Back to [tests](../README.md#required-cases).

A worker test publishes to `memory.New`, runs `worker.Run` in a goroutine with a cancellable context, polls `Acked()` or `DeadLetters()` until a deadline, cancels, and checks that `Run` returned `nil`. Retry delays are set in milliseconds.
