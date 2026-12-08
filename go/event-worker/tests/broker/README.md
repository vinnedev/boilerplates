# tests/broker

Unit tests of `services/broker`: retry policy, router, worker and worker configuration. They run against the [memory driver](../../services/broker/memory/README.md), with no containers.

| File | Covers |
| --- | --- |
| `retry_test.go` | `Delay` stays within `[ceiling/2, ceiling]` for each attempt, including the cap and an attempt far beyond it. `Exhausted` before, at and past the limit. |
| `router_test.go` | Routing by `type`, unknown fields ignored, `ErrMalformedEnvelope` for broken JSON and a malformed `occurred_at`, `ErrUnknownType` for an unknown or missing type, `ErrInvalidPayload`, a handler error returned unchanged, every router sentinel matching `ErrPermanent`, `EnvelopeRoute` receiving the envelope id, and `Encode`. |
| `worker_test.go` | Every row of the [settle decision](../../services/broker/README.md#settle-decision), including a classified domain error and a panic retried until exhausted, the handler timeout, an in-flight message finished after cancellation, the concurrency limit, `NewWorker` input validation and a `Subscribe` error returned by `Run`. |
| `config_test.go` | `Validate` for each invalid field, values read by `DefaultWorkerConfig` with `t.Setenv`, and a malformed value rejected. |

Back to [tests](../README.md#required-cases).

A worker test publishes to `memory.New`, runs `worker.Run` in a goroutine with a cancellable context, polls `Acked()` or `DeadLetters()` until a deadline, cancels, and checks that `Run` returned `nil`. Retry delays are set in milliseconds.
