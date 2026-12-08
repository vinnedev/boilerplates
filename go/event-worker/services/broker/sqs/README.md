# services/broker/sqs

Driver for Amazon SQS, standard and FIFO queues. SQS already has per-message acknowledgement, per-message delay and a receive counter, so mapping it onto the [services/broker](../README.md) contract is direct.

SDK: `github.com/aws/aws-sdk-go-v2/service/sqs`, with credentials from the default chain of `aws-sdk-go-v2/config` (environment, profile, task role). Never credentials in `Config`.

| File | Responsibility |
| --- | --- |
| `config.go` | `Config`, `DefaultConfig()`, `ForWorker()` and `Validate()`: queue URL, DLQ URL, region, optional endpoint, long polling wait, visibility timeout, batch size and receive error delay. |
| `connection.go` | Builds the `*sqs.Client` from the default credential chain and the SDK default HTTP client (TLS 1.2 minimum, no cross-host redirects, `AWS_CA_BUNDLE` honored), with the region and the optional endpoint (emulator). `ping` runs `GetQueueAttributes` on the queue and the DLQ. |
| `subscriber.go` | `ReceiveMessage` loop with long polling, hand-off of each message to the worker channel and release of the messages it could not hand off. |
| `delivery.go` | `Ack`, `Retry` and `DeadLetter` over the receipt handle, `RetryVisibility` and the conversion to `broker.Message`. |
| `publisher.go` | `SendMessage`, with `MessageGroupId` from `Message.Key` and, on FIFO queues, `MessageDeduplicationId` from `Message.ID`. |

Back to [services/broker](../README.md#transport-semantics-map).

## Semantics

| Contract | Implementation |
| --- | --- |
| `Ack` | `DeleteMessage` with the receipt handle. |
| `Retry(delay)` | `ChangeMessageVisibility` with `VisibilityTimeout` equal to the delay rounded up to whole seconds, clamped so the total does not pass 12 hours after the receive. The message reappears on its own. |
| `DeadLetter(reason)` | `SendMessage` to the DLQ with the body and the original message attributes plus `dead_letter_reason`, `original_queue` and `original_message_id`, then `DeleteMessage` on the original. |
| `Attempt` | System attribute `ApproximateReceiveCount`, requested in every `ReceiveMessage`. |
| `ID` | `MessageId`. |
| `Key` | `MessageGroupId`: ordering key on FIFO queues, tenant of [fair queues](https://docs.aws.amazon.com/AWSSimpleQueueService/latest/SQSDeveloperGuide/sqs-fair-queues.html) on standard queues, empty when the producer set none. |
| `Headers` | Message attributes with a string value. Binary attributes are kept on the message but not exposed. |
| `Timestamp` | System attribute `SentTimestamp`. |

Also configure a redrive policy on the queue with `maxReceiveCount` greater than `RETRY_MAX_ATTEMPTS`. The worker dead-letters first, with the reason, and the redrive policy covers a process that dies halfway.

### Failure paths

1. If `SendMessage` to the DLQ fails, the original is not deleted: the driver sets its visibility to `SQS_DEAD_LETTER_BACKOFF` so it comes back after that delay, and returns the send error joined with any visibility error. The message is never lost, and a DLQ outage or a message the DLQ refuses does not turn into a tight receive and dead-letter loop. The redrive policy is the final bound.
2. If the DLQ send succeeds and the `DeleteMessage` fails, the error is returned and the original reappears after its visibility timeout. It can reach the DLQ twice. On a FIFO DLQ the deduplication id is the original `MessageId`, so a second copy within the 5 minute deduplication window is dropped by SQS.
3. If `ChangeMessageVisibility` fails in `Retry`, the error is returned and the message reappears after the visibility timeout set at receive.

### Limits that differ from the contract

| Contract point | What SQS allows | What the driver does |
| --- | --- | --- |
| `Retry(delay)` waits at least `delay` | Visibility is whole seconds and ends at most 12 hours after the receive. | Rounds up to the next second and clamps to the time left in the 12 hour window, measured conservatively from before the `ReceiveMessage` call. A longer delay comes back sooner than asked. With the default `RETRY_MAX_DELAY` of 30s the clamp never applies. |
| `Attempt` increments only on redelivery | `ApproximateReceiveCount` counts every receive, it is approximate on standard queues, and it counts receives by any consumer. | Uses the count as is, minimum 1. A message released before reaching a handler, on shutdown or after the hold limit, also consumes one attempt. |
| At most one copy in the DLQ | Standard queues deliver at least once and have no deduplication. | See [failure paths](#failure-paths). Handlers and DLQ consumers must be idempotent. |
| Up to 10 message attributes | `SendMessage` rejects more than 10. | The reason is stripped of characters SQS rejects in attribute values (control characters other than tab, line feed and carriage return). `DeadLetter` always keeps its three attributes and copies the original attributes in name order until the limit, so a message with 10 headers loses the last 3 in its DLQ copy instead of never reaching the DLQ. |
| Arbitrary body bytes | The body is a string of valid Unicode characters. | `Publish` rejects a body that is not valid UTF-8 with `ErrInvalidBody`. The JSON envelope always is. |
| FIFO ordering | Messages of one `MessageGroupId` are not returned while an earlier one is in flight, but one `ReceiveMessage` can return several messages of the same group. | On a FIFO queue `ForWorker` sets the batch to 1 and `Validate` rejects a larger one, so two messages of a group never reach two workers at once. The cost is one receive call per message. `Publish` to a FIFO queue requires `Message.Key` (`ErrMissingMessageGroup`) and uses `Message.ID` as the deduplication id; without an ID the queue must have `ContentBasedDeduplication` enabled. The DLQ must be FIFO too, and gets the original group. A `Retry` on FIFO blocks the whole group for the delay, which is the price of the order guarantee. |

## Receiving

1. `ReceiveMessage` with `WaitTimeSeconds` from `SQS_WAIT_TIME` (long polling), `VisibilityTimeout` from `SQS_VISIBILITY_TIMEOUT` (the queue default is not used) and `MaxNumberOfMessages` from `SQS_MAX_MESSAGES`, which defaults to the smaller of 10 and `WORKER_CONCURRENCY`, is capped by `WORKER_CONCURRENCY` when set, and is 1 on FIFO queues.
2. Each message of the batch is sent to the worker channel, one at a time, since the channel is unbuffered.
3. When the context is cancelled before a message is handed off, the rest of the batch is released with `ChangeMessageVisibilityBatch` and `VisibilityTimeout` 0, so it is not held for the whole visibility timeout.
4. A message waits in the driver at most `SQS_VISIBILITY_TIMEOUT - (WORKER_HANDLER_TIMEOUT + WORKER_SETTLE_TIMEOUT)`, counted from before the `ReceiveMessage` call. Past this hold limit, the rest of the batch is released the same way and the loop receives again. Every message a worker gets therefore has at least `WORKER_HANDLER_TIMEOUT + WORKER_SETTLE_TIMEOUT` of visibility left.
5. The next receive starts as soon as the last message of a batch is handed off, while the workers may still be busy, so up to one batch waits in the driver. When handlers run close to their timeout, that batch can reach the hold limit and be released, which costs each of its messages one attempt and hides it from other replicas meanwhile. Lower `SQS_MAX_MESSAGES` or raise `SQS_VISIBILITY_TIMEOUT` if logs show `sqs messages released` lines with `cause=hold_limit` under normal load. Releases on shutdown log `cause=cancelled`.
6. Any receive error, including network errors, throttling and a missing queue, is logged at `warn`, and the loop waits `SQS_RECEIVE_ERROR_DELAY` and continues. `Subscribe` returns `nil` only when the context is cancelled and never closes the channel.
7. An in-flight `ReceiveMessage` is cancelled with the context. Messages SQS returned in that aborted response stay invisible until their visibility timeout ends, then come back.

### Visibility timeout

The visibility timeout must exceed `WORKER_HANDLER_TIMEOUT + WORKER_SETTLE_TIMEOUT`; otherwise another replica receives the message while the first one is still processing it. Because the hold limit is counted from before the long poll, `Validate` requires more: `SQS_VISIBILITY_TIMEOUT > WORKER_HANDLER_TIMEOUT + WORKER_SETTLE_TIMEOUT + SQS_WAIT_TIME`, so a message that arrives at the end of a poll still has time to reach a worker. `cmd` passes the processing sum to `Config.ForWorker`. With the defaults (30s + 10s + 20s) the 2 minute default leaves 60s beyond the poll for a batch to reach the workers.

### Lifecycle

`NewSubscriber` loads the AWS configuration once and does no network call. `Ping`, used by the readiness route, runs `GetQueueAttributes` on the queue and the DLQ. Deliveries can be settled after `Subscribe` returned, until `Close`, which makes `Subscribe` return `ErrClosed` at its next loop. Idle HTTP connections belong to the SDK client and expire on their own. Cancel the context of `Subscribe` before `Close`, as `cmd` does. The driver starts no goroutine of its own: the receive loop runs in the caller of `Subscribe`.

## Credentials

Credentials come only from the default chain of `aws-sdk-go-v2/config`: environment, shared profile, web identity, ECS task role or EC2 instance role. `Config` has no credential field and the driver never logs them. Grant the worker role `sqs:ReceiveMessage`, `sqs:DeleteMessage`, `sqs:ChangeMessageVisibility` and `sqs:GetQueueAttributes` on the queue, and `sqs:SendMessage` and `sqs:GetQueueAttributes` on the DLQ, plus `kms:GenerateDataKey` and `kms:Decrypt` when the queues use SSE-KMS.

## Variables

| Variable | Default | Use |
| --- | --- | --- |
| `SQS_QUEUE_URL` | empty | Queue URL. Required. A `.fifo` suffix selects FIFO behavior. |
| `SQS_DLQ_URL` | empty | DLQ URL. Required. Must be FIFO exactly when the queue is FIFO. |
| `SQS_REGION` | empty | Region. Empty uses `AWS_REGION` or the shared profile. One of them is required. |
| `SQS_ENDPOINT` | empty | Custom endpoint, only for the emulator in local development and tests. `http` is accepted for that purpose; user info, query and fragment are rejected. Empty leaves endpoint resolution to the SDK: the AWS endpoint of the region, unless `AWS_ENDPOINT_URL_SQS`, `AWS_ENDPOINT_URL` or a profile `endpoint_url` is set. |
| `SQS_WAIT_TIME` | `20s` | Long polling, whole seconds from `1s` to `20s`. Short polling (`0s`) is rejected because it turns an idle queue into a tight loop of paid calls. |
| `SQS_VISIBILITY_TIMEOUT` | `2m` | Visibility set at receive, whole seconds up to `12h`. Must exceed `WORKER_HANDLER_TIMEOUT + WORKER_SETTLE_TIMEOUT + SQS_WAIT_TIME`, see [visibility timeout](#visibility-timeout). |
| `SQS_MAX_MESSAGES` | `WORKER_CONCURRENCY`, at most `10` | Messages per `ReceiveMessage`, from 1 to 10, never more than `WORKER_CONCURRENCY`. Always 1 on FIFO queues. |
| `SQS_RECEIVE_ERROR_DELAY` | `5s` | Wait after a receive error before polling again. |
| `SQS_DEAD_LETTER_BACKOFF` | `30s` | Visibility given to a message whose `SendMessage` to the DLQ failed, before it is received again. |

## Local development

`docker-compose.sqs.yml` runs [ElasticMQ](https://github.com/softwaremill/elasticmq) (`softwaremill/elasticmq-native:1.7.1`, pinned by digest), an SQS-compatible server that needs no account or token, on `127.0.0.1:9324`, with the queues `events` and `events-dlq` and a redrive policy of 10 receives. The SDK still signs requests, so export any non-empty `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY` for local runs. ElasticMQ ignores them; never point `SQS_ENDPOINT` at a server you do not trust while real credentials are in the environment.

LocalStack is not used: since release 2026.03.0 its image requires an auth token to start, and the last token-free community tags no longer receive fixes.

For integration tests, see [tests/sqs](../../../tests/sqs/README.md).
