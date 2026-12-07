# services/broker/kafka

Driver for Kafka and protocol-compatible brokers (Redpanda, Amazon MSK, Confluent Cloud). Kafka does not acknowledge individual messages: the consumer advances one offset per partition. That makes this the driver that works hardest to honor the [services/broker](../README.md) contract.

SDK: pick one pure Go client, such as `github.com/twmb/franz-go` or `github.com/segmentio/kafka-go`, and use only that one. Function names below describe behavior, not a specific API.

Same files as the [AMQP driver](../amqp/README.md), with `topology.go` replaced by `offsets.go`:

| File | Responsibility |
| --- | --- |
| `config.go` | Brokers, topic, consumer group, retry and DLQ topics, TLS and SASL. |
| `connection.go` | Consumer group client and producer with `acks=all` and idempotence enabled. |
| `offsets.go` | Tracks completed offsets per partition and commits only the highest contiguous one. |
| `subscriber.go` | Fetch loop, partition pause while the worker is full, and rebalance handling. |
| `delivery.go` | `Ack`, `Retry` and `DeadLetter` over the offset tracker and the producer. |
| `publisher.go` | Producer using the message key as the partition key. |

Back to [services/broker](../README.md#transport-semantics-map).

## Semantics

| Contract | Implementation |
| --- | --- |
| `Ack` | Marks the offset as done. The periodic commit sends the highest contiguous done offset of each partition. |
| `Retry(delay)` | Produces the message to `<topic>.retry` with `x-attempt = Attempt + 1` and `x-not-before` (UTC release time), waits for the producer ack and marks the original. |
| `DeadLetter(reason)` | Produces to `<topic>.dlq` with `x-dead-letter-reason`, `x-original-topic`, `x-original-partition` and `x-original-offset`, waits for the ack and marks the original. |
| `Attempt` | `x-attempt` header, default 1. |
| `ID` | `<topic>/<partition>/<offset>`. |
| `Key` | Record key. |

The same subscriber consumes the main topic and `<topic>.retry`. For retry records whose `x-not-before` lies in the future, the driver pauses that partition until the release time and resumes it, without blocking the main topic.

## Ordering and concurrency

Kafka guarantees order per partition. To keep it, the subscriber hands the worker at most one in-flight message per key. When the domain does not depend on order, messages from the same partition may run in parallel, and the offset tracker guarantees the commit never moves past a message still in progress.

```go
type partitionOffsets struct {
	committed int64
	done      map[int64]struct{}
}

func (p *partitionOffsets) complete(offset int64) int64 {
	p.done[offset] = struct{}{}

	for {
		next := p.committed + 1
		if _, ok := p.done[next]; !ok {
			return p.committed
		}

		delete(p.done, next)
		p.committed = next
	}
}
```

## Rebalance

When partitions are revoked, stop handing out their messages, wait for in-flight ones up to `WORKER_SETTLE_TIMEOUT` and commit synchronously whatever is contiguous. Anything unfinished is reprocessed by the new owner, which is safe because handlers are idempotent.

## Variables

| Variable | Default | Use |
| --- | --- | --- |
| `KAFKA_BROKERS` | empty | Comma-separated list. Required. |
| `KAFKA_TOPIC` | empty | Main topic. Required. |
| `KAFKA_GROUP_ID` | `SERVICE_NAME` | Consumer group. |
| `KAFKA_RETRY_TOPIC` | `<topic>.retry` | Retry topic. |
| `KAFKA_DLQ_TOPIC` | `<topic>.dlq` | Failure topic. |
| `KAFKA_COMMIT_INTERVAL` | `1s` | Offset commit frequency. |
| `KAFKA_TLS` | `false` | Enables TLS. |
| `KAFKA_SASL_MECHANISM` | empty | `PLAIN`, `SCRAM-SHA-256` or `SCRAM-SHA-512`, picked from a lookup table. |
| `KAFKA_SASL_USERNAME`, `KAFKA_SASL_PASSWORD` | empty | Credentials, sourced from a secret manager. |

For integration tests, run the official `apache/kafka` image or `redpandadata/redpanda` with Testcontainers, as described in [tests](../../../tests/README.md#integration).
