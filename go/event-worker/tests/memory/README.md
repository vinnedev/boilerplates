# tests/memory

Tests of the [memory driver](../../services/broker/memory/README.md). No containers, so they run under `-short`.

| File | Covers |
| --- | --- |
| `contract_test.go` | Runs the shared [contract suite](../testbroker/README.md) through `testbroker.Run` with a fresh `memory.New(8)` per case, a 20ms retry delay and a 2s timeout. `Ping` reports an error after `Close`. |
| `subscribe_test.go` | With a capacity of 1, a full queue and no worker reading the channel, `Subscribe` returns `nil` within 2 seconds of the cancel instead of blocking on the message it took. |

Back to [tests](../README.md). The memory driver itself is used by [tests/broker](../broker/README.md) and [tests/item](../item/README.md).
