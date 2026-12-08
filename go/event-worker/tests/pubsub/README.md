# tests/pubsub

Integration tests of the [Pub/Sub driver](../../services/broker/pubsub/README.md) against the official Pub/Sub emulator (`gcr.io/google.com/cloudsdktool/google-cloud-cli:<version>-emulators`, pinned by tag and digest in `main_test.go`, overridable with `PUBSUB_TEST_IMAGE`). `TestMain` starts one emulator per run through the `testcontainers-go` gcloud module and exports its address as `PUBSUB_EMULATOR_HOST`, the only way the client finds it. Under `-short` the container is not started and only the configuration tests run.

| File | Covers |
| --- | --- |
| `main_test.go` | Emulator lifecycle, a fresh topic, dead-letter topic, subscription (retry policy of 1s to 10s, dead letter policy with 5 attempts) and dead-letter reader per test, and the subscribe helpers. |
| `contract_test.go` | Runs the shared [contract suite](../testbroker/README.md). `RetryDelay` is 0 because `Retry` ignores the delay, see below. |
| `delivery_test.go` | The dead-letter topic receives the body with `dead_letter_reason`, `original_subscription`, `original_message_id` and `failed_at`, and the original is acknowledged. `Attempt` follows `DeliveryAttempt` (1, 2, 3). Redelivery after `Retry` waits for the subscription minimum backoff, whatever delay is passed. Flow control never hands out more than `MaxOutstandingMessages`. `Close` releases unsettled deliveries so another subscriber receives them. `Ping` fails for a missing subscription. |
| `config_test.go` | `Validate`, `DefaultConfig` (including the `WORKER_CONCURRENCY` default for the outstanding limit) and constructors rejecting invalid configuration with `ErrInvalidConfig`. |

## Emulator limits

1. The first `Nack` of a message is redelivered at once; the retry policy backoff only applies from the second `Nack`. The contract suite therefore cannot assert a delay on the first retry, and `TestRetryDelayComesFromSubscriptionPolicy` measures the third delivery.
2. The emulator fills `DeliveryAttempt` even without a dead letter policy, so the "Attempt stays 1 without a policy" behavior of the real service is not testable here.
3. Exactly-once delivery, ordering guarantees across streams and IAM are not emulated.

Back to [tests](../README.md#integration).
