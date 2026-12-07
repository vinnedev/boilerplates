# Recipe: new transport

Steps to add a broker driver, such as NATS JetStream or Azure Service Bus. The domains, the router and the worker do not change.

Back to [docs](README.md).

## 1. Map the semantics

Before writing code, fill this table for the transport and add it to the driver README, as the existing drivers do in the [transport semantics map](../services/broker/README.md#transport-semantics-map).

| Contract | Question to answer |
| --- | --- |
| `Ack` | Which call removes a single message for good? |
| `Retry(delay)` | Can the transport redeliver one message after a delay? If not, what is the closest behavior, and how does the driver document it? |
| `DeadLetter(reason)` | Is there a native dead-letter destination? How is the reason attached? Is the original removed only after the destination confirms? |
| `Attempt` | Where does the delivery count come from: a broker attribute or a header the driver maintains? |
| Fetch limit | How does the driver avoid pulling more than `WORKER_CONCURRENCY` messages? |
| Ordering | What does the transport guarantee, and per which key? |
| Reconnection | Does the SDK reconnect by itself, or must `Subscribe` loop? |

For example, NATS JetStream maps to `Ack()`, `NakWithDelay(delay)`, publishing to a dead-letter subject then `Term()`, and `NumDelivered` from the message metadata. Confirm each call in the SDK documentation before relying on it.

## 2. Create the package

Create `services/broker/<driver>/` with `config.go`, `connection.go`, `subscriber.go`, `delivery.go` and `publisher.go`, plus a file for transport-specific concerns (`topology.go` for AMQP, `offsets.go` for Kafka). Follow the [AMQP driver](../services/broker/amqp/README.md) as the reference shape.

Rules:

1. Import only `services/broker`, `config` and the SDK.
2. Constructors validate `Config` and return concrete types.
3. Every variable uses the `<DRIVER>_` prefix and appears in the driver README table and in `.env.example`.
4. Credentials come from the SDK default chain or a secret manager, never from defaults in code.

## 3. Honor the subscriber contract

Implement the five rules in [Subscriber](../services/broker/README.md#subscriber): reconnect without returning, return `nil` on cancel, never close the channel, keep the session open until `Close`, and bound fetching.

## 4. Register it

Add one entry to the registry in [cmd/drivers.go](../cmd/README.md#driversgo) with a factory that reads the driver `DefaultConfig()`.

## 5. Test

Create `tests/<driver>/` with `contract_test.go` running [testbroker.RunContract](../tests/testbroker/README.md) against the broker in a container, plus a reconnection test. The driver is done when the contract suite passes under `-race`.
