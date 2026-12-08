# tests/push

Tests of the [push driver](../../services/broker/push/README.md) over real HTTP with `httptest`. No containers, so they run under `-short`.

| File | Covers |
| --- | --- |
| `bridge_test.go` | Shared helpers: `testConfig` with a 36-character token, `newSubscriber` mounting the subscriber on a `ServeMux` behind an `httptest.Server`, and `bridge`, a `broker.Publisher` that posts each message like a real bridge and repeats the post after `Retry-After` while the answer is `503`. |
| `contract_test.go` | Runs the shared [contract suite](../testbroker/README.md) through `testbroker.Run`, with the bridge as publisher and a 1s retry delay, the smallest `Retry-After` can express. |
| `subscriber_test.go` | `202`, `503` with `Retry-After` rounded up, and `422` per worker decision, with `Cache-Control: no-store`. Requests rejected before the worker: missing or wrong token, wrong scheme, wrong media type, query string, oversized body. `503` with `Retry-After: 1` before `Subscribe` and when no worker takes the request. Header mapping, with only `traceparent` forwarded. `Config.Validate` for each invalid field. |

Back to [tests](../README.md).

The bridge is test code, not a reference implementation for a platform. The guidance for real bridges is in the [driver README](../../services/broker/push/README.md#bridge-guidance).
