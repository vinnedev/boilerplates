# tests/amqp

Integration tests of the [AMQP driver](../../services/broker/amqp/README.md) against LavinMQ (`cloudamqp/lavinmq`) or RabbitMQ (`rabbitmq:management`) in a container. Each driver folder (`tests/kafka`, `tests/sqs`, `tests/pubsub`) follows the same shape.

| File | Covers |
| --- | --- |
| `contract_test.go` | Runs the shared [contract suite](../testbroker/README.md) with a factory that creates a subscriber and a publisher on a fresh queue. |
| `topology_test.go` | Main, `.retry` and `.dlq` queues exist with the documented arguments, and a retried message comes back through the retry queue with `x-attempt` incremented. |
| `reconnect_test.go` | Closing the connection from the broker side, then the subscriber keeps delivering after `AMQP_RECONNECT_DELAY`. |

Back to [tests](../README.md#integration).
