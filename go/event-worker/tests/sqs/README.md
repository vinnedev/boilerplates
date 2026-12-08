# tests/sqs

Integration tests of the [SQS driver](../../services/broker/sqs/README.md) against ElasticMQ (`softwaremill/elasticmq-native:1.7.1`) in a container, started once in `TestMain` and skipped under `-short`. ElasticMQ needs no account or token. Override the image with `SQS_TEST_IMAGE`. `TestMain` replaces the AWS credentials of the environment with dummy values and drops any profile, so real credentials are never signed into requests to the emulator.

| File | Covers |
| --- | --- |
| `main_test.go` | Emulator lifecycle, one queue and one DLQ per test named after `t.Name()`, an admin SDK client to inspect queues, and polling helpers with a deadline. |
| `contract_test.go` | Runs the shared [contract suite](../testbroker/README.md) with `RetryDelay` of 1s, since SQS visibility has one-second granularity. |
| `delivery_test.go` | The DLQ receives the body, the original attributes and `dead_letter_reason`, `original_queue` and `original_message_id`, and the original is deleted. With 10 attributes the reason, stripped of control characters, still reaches the DLQ. A failed DLQ send keeps the original and makes it visible again after `DeadLetterBackoff`. `Attempt` comes from `ApproximateReceiveCount`, including receives by another consumer. `Retry(48h)` is clamped and accepted. Messages held in a batch are released on cancel and after the hold limit. `Subscribe` keeps polling while the queue is missing and delivers once it exists. `Ping` checks both queues. FIFO keys round-trip and reach the FIFO DLQ as `MessageGroupId`. A FIFO group gets its second message only after the first is settled. `Publish` rejects a body that is not UTF-8. |
| `config_test.go` | `Validate`, `ForWorker`, `DefaultConfig` and `RetryVisibility`, without Docker. |

## Emulator limits

ElasticMQ honors `ChangeMessageVisibility`, `ApproximateReceiveCount`, message attributes, the 10 attribute limit, `ChangeMessageVisibilityBatch` and FIFO groups, which is what the contract depends on. It does not reject a visibility above the 12 hour window, so the clamp is proven by the `RetryVisibility` table and the integration test only shows that the clamped call succeeds. It does not check signatures, IAM, KMS or throttling, and its receive count is exact where SQS standard queues are approximate.

Back to [tests](../README.md#integration).
