# services/broker/kafka

Driver for Kafka and protocol-compatible brokers (Redpanda, Amazon MSK, Confluent Cloud). Kafka does not acknowledge individual messages: the consumer advances one offset per partition. That makes this the driver that works hardest to honor the [services/broker](../README.md) contract.

SDK: `github.com/twmb/franz-go` (`pkg/kgo`), pure Go, with `pkg/kmsg` from the same project for the commit response types. No other Kafka client is imported.

Same files as the [AMQP driver](../amqp/README.md), with `topology.go` replaced by `offsets.go`:

| File | Responsibility |
| --- | --- |
| `config.go` | `Config`, `DefaultConfig()` and `Validate()`: brokers, topic, consumer group, retry and DLQ topics, TLS and SASL. `LogValue()` keeps brokers and credentials out of logs. |
| `connection.go` | Builds the consumer group client and the producer with `acks=all` and idempotence enabled. `produce` sends one record and waits for the broker acknowledgement. SASL mechanisms and log levels in lookup tables. |
| `offsets.go` | `OffsetTracker`: unfinished offsets per partition and per assignment, and the commit position that never passes one of them. |
| `subscriber.go` | `Subscriber`: fetch loop, in-flight limit, partition pause for retry records, periodic commit and rebalance handling. |
| `delivery.go` | `Ack`, `Retry` and `DeadLetter` over the offset tracker and the producer, and the conversion from a record to `broker.Message`. |
| `publisher.go` | `Publisher`: producer using the message key as the partition key. |

Back to [services/broker](../README.md#transport-semantics-map). Tests in [tests/kafka](../../../tests/kafka/README.md).

## Semantics

| Contract | Implementation |
| --- | --- |
| `Ack` | Marks the offset as done. The periodic commit sends the lowest unfinished offset of each partition, so nothing unfinished is ever skipped. |
| `Retry(delay)` | Produces the message to `<topic>.retry` with `x-attempt = Attempt + 1` and `x-not-before` (UTC release time, RFC 3339 with nanoseconds), waits for the producer ack and marks the original. |
| `DeadLetter(reason)` | Produces to `<topic>.dlq` with `x-dead-letter-reason`, `x-original-topic`, `x-original-partition` and `x-original-offset`, waits for the ack and marks the original. |
| `Attempt` | `x-attempt` header of a record read from the retry topic. A record from the main topic is always attempt 1, whatever its headers say. |
| `ID` | `<topic>/<partition>/<offset>`. |
| `Key` | Record key. |
| `Timestamp` | Record timestamp. A retried message carries the time it was written to the retry topic. |

The same subscriber consumes the main topic and `<topic>.retry`. For retry records whose `x-not-before` lies in the future, the driver pauses that partition, rewinds it to the record and resumes it at the release time, without blocking the main topic.

1. The delay is a lower bound. A resumed partition joins the next fetch, which can add up to the fetch wait of 500ms on an idle consumer, and a record behind another one with a later release time in the same retry partition waits for it.
2. The hold is capped at `RETRY_MAX_DELAY` counted from the moment the record is first read, which never shortens a delay produced by the retry policy. A record written to the retry topic with a release time far in the future is delivered after that cap instead of blocking its partition.
3. Release times are wall-clock UTC written by the instance that retried, so instances need synchronized clocks.
4. The origin headers are written once, by the first `Retry` or `DeadLetter`, and travel with the record. A message dead-lettered after three retries still points to its offset in the main topic. Origin headers that arrive on a main topic record are overwritten.
5. The dead-letter reason is untrusted text: invalid UTF-8 is replaced, every non-printable character (control, invisible, bidirectional override, line separator) becomes a space and the value is cut at 1024 bytes. The driver never logs it.
6. `Retry` and `DeadLetter` records keep the key, so a retried message lands on the same partition number of the retry topic as its key dictates.

## Fetch loop

```go
func (s *Subscriber) fetch(ctx context.Context, consumer *kgo.Client, deliveries chan<- broker.Delivery) error {
	for ctx.Err() == nil {
		now := time.Now()

		s.resume(consumer, now)

		if pending, ok := s.due(now); ok {
			s.redeliver(ctx, deliveries, pending)

			continue
		}

		if !s.reserve(ctx, now) {
			continue
		}

		handed, err := s.next(ctx, consumer, deliveries)
		if !handed {
			s.release("")
		}

		if errors.Is(err, kgo.ErrClientClosed) {
			return s.stopped(ctx)
		}

		if err != nil {
			s.backoff(ctx)
		}
	}

	return nil
}
```

1. `slots` is a semaphore with `KAFKA_MAX_IN_FLIGHT` places. `reserve` takes a place before the poll and the delivery gives it back when it is settled, so the driver never holds more than that many unsettled messages, counting the ones waiting for a redelivery. It plays the role of the AMQP prefetch.
2. Each iteration polls one record. The client keeps at most one fetch response of up to 1 MiB per broker in memory and asks for the next one only after the previous was fully polled. A compressed batch may expand to 16 MiB at most: past that the client stops the partition and every poll reports the error, instead of the process running out of memory.
3. The group client runs with `BlockRebalanceOnPoll`: between the poll and `AllowRebalance` no partition can be revoked, so a record is never handed out for a partition lost in between. When the worker is slow to take the delivery and a rebalance is waiting, the loop gives the record back (rewinds the partition) and lets the rebalance run.
4. The group client is created by the first `Subscribe`, never by `NewSubscriber`. A standby process (`WORKER_ENABLED=false`) answers `Ping` through the producer and does not join the group, so it does not take partitions it would not consume.
5. Reconnection belongs to the client: it redials brokers and rejoins the group by itself. `Subscribe` logs fetch errors, waits `KAFKA_RECONNECT_DELAY` and polls again. It returns only when the context is cancelled (`nil`) or after `Close` (`ErrClosed`).

## Ordering and concurrency

Kafka guarantees order per partition. To keep it, the subscriber hands the worker at most one in-flight message per key: a record whose key is being processed waits, and the records behind it wait with it. The fetch loop is a single goroutine, so while it waits for a key it hands out nothing from other partitions either. Records without a key carry no ordering promise and run in parallel up to `KAFKA_MAX_IN_FLIGHT`, and the offset tracker guarantees the commit never moves past a message still in progress.

A message that goes through the retry topic is processed after later messages with the same key. Kafka cannot hold a partition back for one record without blocking every key in it, so handlers still need the version guard described in [database](../../../database/README.md#idempotent-writes).

```go
type partitionOffsets struct {
	generation uint64
	pending    []Position
	next       Position
	committed  int64
}

func (p *partitionOffsets) position() Position {
	lowest := p.next

	for _, unfinished := range p.pending {
		if unfinished.Offset < lowest.Offset {
			lowest = unfinished
		}
	}

	return lowest
}
```

The tracker stores the unfinished offsets instead of the finished ones. Memory stays proportional to the in-flight messages, and offsets that are not consecutive (compacted topics, transaction markers) need no special case: the commit position is the lowest unfinished offset, or the offset after the last record handed out when nothing is pending.

## Unconfirmed retry or dead letter

Kafka has no negative acknowledgement. When the produce to the retry or the dead-letter topic fails, the driver returns the error, leaves the offset unfinished and hands the same record to the worker again after `KAFKA_RECONNECT_DELAY`, with the same `Attempt`. The partition keeps flowing meanwhile and its commit stays behind that record.

The record keeps its place in `slots` and its key while it waits, so unconfirmed messages are bounded by `KAFKA_MAX_IN_FLIGHT` and consumption stops when all places are taken by them. A record the destination can never accept, such as one that exceeds the size limit of the producer or the broker once the headers are added, repeats this cycle until an operator intervenes: the driver does not drop it and does not write a truncated copy.

When the settle context ends before the broker answers, the method returns the context error and the outcome is decided by the answer when it arrives: an acknowledged record marks the original, a failed one schedules the redelivery. Success is never reported for a write the broker did not confirm.

## Rebalance

The group uses the cooperative sticky balancer of the client, so a rebalance revokes only the partitions that move.

When partitions are revoked, stop handing out their messages, wait for in-flight ones up to `WORKER_SETTLE_TIMEOUT` and commit synchronously whatever is contiguous. Anything unfinished is reprocessed by the new owner, which is safe because handlers are idempotent. Settling a delivery of a partition that is gone returns `ErrRevoked`, and `Retry` and `DeadLetter` do not produce a copy for it.

The same commit runs when `Subscribe` returns and in `Close`. Deliveries received before the cancellation can be settled until `Close`, which commits them and leaves the group.

## Topics

| `KAFKA_AUTO_CREATE_TOPICS` | Behavior | Use |
| --- | --- | --- |
| `false` (default) | The three topics must exist. | Shared and production clusters, where infrastructure code owns partitions, replication, retention and ACLs. |
| `true` | The client asks the broker to create missing topics with the broker defaults. It needs `auto.create.topics.enable` on the broker. | Local development with [docker-compose.kafka.yml](../../../docker-compose.kafka.yml). |

Give the retry topic at least the retention of the longest delay, and the dead-letter topic the time the team needs to act on it.

## Security

1. `KAFKA_TLS=true` verifies the broker certificate against the system trust store, with TLS 1.2 as the minimum. A private certificate authority is added to the trust store of the image or through `SSL_CERT_FILE`. There is no option to skip verification.
2. `KAFKA_SASL_MECHANISM` selects `PLAIN`, `SCRAM-SHA-256` or `SCRAM-SHA-512` from a lookup table. `PLAIN` is rejected without TLS because it sends the password in clear text.
3. Brokers are `host:port` entries. An entry with a scheme or credentials is rejected, and validation errors never echo the value.
4. Only this service needs `WRITE` on the retry and dead-letter topics. Restrict it: whoever writes to the retry topic controls `x-attempt`, the origin headers and, up to `RETRY_MAX_DELAY`, the release time.
5. Warnings of the client library are forwarded to the service logger. They can name broker hosts and ports, never credentials or record contents.

## Variables

| Variable | Default | Use |
| --- | --- | --- |
| `KAFKA_BROKERS` | empty | Comma-separated `host:port` list. Required. |
| `KAFKA_TOPIC` | empty | Main topic. Required. |
| `KAFKA_GROUP_ID` | `SERVICE_NAME` | Consumer group. `SERVICE_NAME` is also the client id. |
| `KAFKA_RETRY_TOPIC` | `<topic>.retry` | Retry topic. |
| `KAFKA_DLQ_TOPIC` | `<topic>.dlq` | Failure topic. |
| `KAFKA_MAX_IN_FLIGHT` | `WORKER_CONCURRENCY` | Unsettled messages the driver hands out at most. Keep it at or below `WORKER_CONCURRENCY`. |
| `KAFKA_COMMIT_INTERVAL` | `1s` | Offset commit frequency. |
| `KAFKA_RECONNECT_DELAY` | `5s` | Wait after a fetch error, and before a message whose retry or dead letter was not confirmed is handed out again. |
| `KAFKA_AUTO_CREATE_TOPICS` | `false` | Lets the broker create missing topics. See [Topics](#topics). |
| `KAFKA_TLS` | `false` | Enables TLS. |
| `KAFKA_SASL_MECHANISM` | empty | `PLAIN`, `SCRAM-SHA-256` or `SCRAM-SHA-512`, picked from a lookup table. |
| `KAFKA_SASL_USERNAME`, `KAFKA_SASL_PASSWORD` | empty | Credentials, sourced from a secret manager. |

The driver also reads `WORKER_SETTLE_TIMEOUT` (wait for in-flight messages on revocation, and the limit of each offset commit) and `RETRY_MAX_DELAY` (cap of the hold of a retry record). Intervals shorter than 10ms are rejected.

For integration tests, run the official `apache/kafka` image or `redpandadata/redpanda` with Testcontainers, as described in [tests](../../../tests/README.md#integration).
