# services/broker/sqs

Driver for Amazon SQS, standard and FIFO queues. SQS already has per-message acknowledgement, per-message delay and a receive counter, so mapping it onto the [services/broker](../README.md) contract is direct.

SDK: `github.com/aws/aws-sdk-go-v2/service/sqs`, with credentials from the default chain of `aws-sdk-go-v2/config` (environment, profile, task role). Never credentials in `Config`.

| File | Responsibility |
| --- | --- |
| `config.go` | Queue URL, DLQ URL, region, long polling wait and visibility timeout. |
| `connection.go` | Builds the `*sqs.Client` with the region and the optional endpoint (LocalStack). |
| `subscriber.go` | `ReceiveMessage` loop with long polling, sending each message to the worker channel. |
| `delivery.go` | `Ack`, `Retry` and `DeadLetter` over the receipt handle. |
| `publisher.go` | `SendMessage`, with `MessageGroupId` and `MessageDeduplicationId` on FIFO queues. |

Back to [services/broker](../README.md#transport-semantics-map).

## Semantics

| Contract | Implementation |
| --- | --- |
| `Ack` | `DeleteMessage` with the receipt handle. |
| `Retry(delay)` | `ChangeMessageVisibility` with `VisibilityTimeout` equal to the delay in seconds, capped at 12 hours. The message reappears on its own. |
| `DeadLetter(reason)` | `SendMessage` to the DLQ with attributes `dead_letter_reason` and `original_queue`, then `DeleteMessage` on the original. |
| `Attempt` | System attribute `ApproximateReceiveCount`, which must be requested in `ReceiveMessage`. |
| `ID` | `MessageId`. |
| `Key` | `MessageGroupId` on FIFO queues, empty on standard queues. |

Also configure a redrive policy on the queue with `maxReceiveCount` greater than `RETRY_MAX_ATTEMPTS`. The worker dead-letters first, with the reason, and the redrive policy covers a process that dies halfway.

## Receiving

1. `ReceiveMessage` with `WaitTimeSeconds` 20 (long polling) and `MaxNumberOfMessages` equal to the smaller of 10 and `WORKER_CONCURRENCY`.
2. The queue visibility timeout must exceed `WORKER_HANDLER_TIMEOUT + WORKER_SETTLE_TIMEOUT`. Otherwise another replica receives the same message while the first one is still processing it.
3. Each message of the batch is sent to the worker channel. If the context is cancelled before the send, the message is not deleted and comes back once its visibility expires.
4. Network errors and throttling are transient: wait `SQS_RECONNECT_DELAY` and continue the loop.

On FIFO queues, messages with the same `MessageGroupId` are delivered only after the previous one is deleted, so per-group order holds without extra work in the worker.

## Variables

| Variable | Default | Use |
| --- | --- | --- |
| `SQS_QUEUE_URL` | empty | Queue URL. Required. |
| `SQS_DLQ_URL` | empty | DLQ URL. Required. |
| `AWS_REGION` | empty | Read by the SDK. |
| `SQS_WAIT_TIME` | `20s` | Long polling, at most 20s. |
| `SQS_ENDPOINT` | empty | LocalStack only, for development and tests. |
| `SQS_RECONNECT_DELAY` | `5s` | Wait after a receive error. |

For integration tests, run `localstack/localstack` with Testcontainers, as described in [tests](../../../tests/README.md#integration).
