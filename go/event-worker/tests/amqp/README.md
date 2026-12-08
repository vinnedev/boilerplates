# tests/amqp

Integration tests of the [AMQP driver](../../services/broker/amqp/README.md) against a real broker in a container. The other driver folders ([tests/kafka](../kafka/README.md), [tests/sqs](../sqs/README.md), [tests/pubsub](../pubsub/README.md)) follow the same shape.

| File | Covers |
| --- | --- |
| `main_test.go` | `TestMain` starts one broker for the whole package and stores its address. Helpers: `requireBroker`, `testConfig` with a queue name derived from `t.Name()` and `DeclareTopology: true`, and a TCP proxy that can cut every open connection. |
| `contract_test.go` | Runs the shared [contract suite](../testbroker/README.md) through `testbroker.Run`, with a 300ms retry delay and a factory that creates a subscriber and a publisher on a fresh queue. |
| `topology_test.go` | `Ping` fails in passive mode while the queues are missing and succeeds once a declaring subscriber created them. A dead-lettered message reaches `<queue>.dlq` with `x-dead-letter-reason`, `x-original-queue`, its body and its message id. `Config.Validate` for each invalid field, and a malformed URL whose error does not contain the password. A `Retry` after `<queue>.retry` was deleted fails with `ErrUnroutable` and the message comes back to the queue. A publish to an exchange with an unbound routing key fails with `ErrUnroutable`, and the bound key still works. A message carrying `CC` and `BCC` headers is dead-lettered without them, no copy reaches the queue they named, and `traceparent` survives. |
| `reconnect_test.go` | The subscriber connects through the proxy and the publisher connects directly. After each received message the proxy drops the connection, and the next message still arrives after the redial. |

Back to [tests](../README.md#integration).

## Broker image

`AMQP_TEST_IMAGE` selects the image, `rabbitmq:4-management-alpine` by default, the same as `docker-compose.amqp.yml`. The driver is verified against both supported brokers:

```sh
go test -race -count=1 ./tests/amqp/...
AMQP_TEST_IMAGE=cloudamqp/lavinmq:2.12.1 go test -race -count=1 ./tests/amqp/...
```

Under `-short`, `TestMain` starts no container and every test that needs the broker skips, so only `TestConfigValidate` and `TestConfigValidateDoesNotEchoTheURL` run.

## Reconnection

The proxy listens on a local port and relays to the broker. `drop()` closes every relayed connection, which the subscriber sees as a closed delivery stream: it discards the session, waits `ReconnectDelay` (100ms in the tests) and dials again through the proxy.

A message that was in flight when the connection dropped returns to the queue and can be delivered again after the reconnect. `awaitBody` therefore acks and skips any delivery whose body is not the one expected, and checks only that the expected body arrives within 20 seconds. The test proves recovery, not exactly-once delivery, which no transport here promises.
