# tests/kafka

Tests of the [Kafka driver](../../services/broker/kafka/README.md). The integration tests run against the official `apache/kafka` image in a container started once in `TestMain`, and each test creates its own topics and consumer group. `KAFKA_TEST_IMAGE` selects another image tag. The unit tests need no broker and run under `-short`.

| File | Covers |
| --- | --- |
| `main_test.go` | Starts the broker and advertises the mapped port, plus the helpers that create topics, subscribers and raw clients. |
| `contract_test.go` | Runs the shared [contract suite](../testbroker/README.md) with a factory that creates a subscriber and a publisher on fresh topics. |
| `offsets_test.go` | Unit tests of the offset tracker: completion out of order never moves the commit position past an unfinished offset, gaps between offsets, stale tickets after a revocation and the wait for in-flight offsets. |
| `retry_test.go` | The retry record carries `x-attempt`, `x-not-before` and the origin, a retry record is not delivered before `x-not-before` while the main topic keeps flowing, the hold is capped at the maximum retry delay, and headers on a main topic record cannot forge the attempt or the origin. |
| `deadletter_test.go` | The dead-letter record carries the reason and the origin headers, the reason is sanitized as untrusted text, and a dead letter the broker did not confirm returns an error and is delivered again. |
| `restart_test.go` | After a restart on the same group, acked messages are not redelivered and everything from the first unsettled offset is. Settling after `Close` reports the lost assignment. |
| `rebalance_test.go` | When a second member joins, the partitions that move are committed by the member that loses them, so the new owner does not receive what was already acked. |
| `ordering_test.go` | Two messages with the same key are never in flight together, every settlement releases the key, and messages without a key run in parallel. |
| `subscriber_test.go` | `Ping` against the broker, `Ping` bounded by its context when the broker does not answer, a second concurrent `Subscribe`, `Subscribe` after `Close`, and a new `Subscribe` on the same subscriber. |
| `config_test.go` | `Validate()`, `DefaultConfig()` and the absence of credentials in validation errors and in the logged form of the configuration. |

Reconnection is owned by the client library and is not simulated here: the advertised listener of a Kafka broker makes a TCP proxy in front of it ineffective.

Back to [tests](../README.md#integration).
