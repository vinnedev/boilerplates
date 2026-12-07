# services/broker/push

Driver for transports that push each message to the service over HTTP instead of letting it pull: a Cloudflare Queues consumer Worker forwarding to a container, Google Pub/Sub push subscriptions, or any bridge that calls an endpoint per message. The upstream owns retries and dead-lettering, and the HTTP status code is the settlement.

`sync-service` runs this shape in production as its `cloudflare` transport: a Worker consumes the queue, posts each event to `/internal/sync/events` with a bearer token, and maps the response status to `ack`, dead-letter or `retry`.

| File | Responsibility |
| --- | --- |
| `config.go` | Path, bearer token, body limit, wait timeout and the status table. |
| `subscriber.go` | `Subscriber` implementing both `broker.Subscriber` and `http.Handler`. |
| `delivery.go` | `Delivery` whose `Ack`, `Retry` and `DeadLetter` hand a decision back to the waiting HTTP request. |

Back to [services/broker](../README.md#transport-semantics-map). Mounted on the HTTP server in [cmd](../../../cmd/README.md#http-server).

## How it fits the contract

The HTTP handler does not process the message itself. It turns the request into a `Delivery`, sends it to the same worker channel the pull drivers use, and waits for the worker to settle it. Concurrency limits, timeouts, panic recovery, classification and logging stay in the [worker](../README.md#worker), unchanged.

```go
func (s *Subscriber) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	message, status := s.decode(request)
	if status != 0 {
		writer.WriteHeader(status)

		return
	}

	current := newDelivery(message)

	select {
	case s.deliveries() <- current:
	case <-request.Context().Done():
		writer.WriteHeader(http.StatusServiceUnavailable)

		return
	case <-time.After(s.config.WaitTimeout):
		writer.WriteHeader(http.StatusServiceUnavailable)

		return
	}

	decision := current.wait(request.Context())
	writeDecision(writer, decision)
}
```

`Subscribe(ctx, deliveries)` stores the channel and blocks until the context is cancelled. Before `Subscribe` runs, or after it returns, `ServeHTTP` answers `503` so the upstream retries elsewhere or later.

## Status table

| Worker decision | Status | Cloudflare Queues bridge | Pub/Sub push |
| --- | --- | --- | --- |
| `Ack` | `202 Accepted` | `message.ack()` | Success status: acknowledged |
| `Retry(delay)` | `503 Service Unavailable` with `Retry-After` in seconds | `message.retry({ delaySeconds })` | Redelivered by the subscription retry policy |
| `DeadLetter(reason)` | `422 Unprocessable Entity` | Sent to the dead-letter queue, then `message.ack()` | Not dead-lettered at once: see below |
| Request rejected before the worker | `401` bad token, `413` body too large, `400` malformed request | `400` and `413` go to the dead-letter queue | Redelivered until the dead letter policy limit |

The table lives in `config.go` as a `map` from decision to status, and the bridge keeps the inverse table. Change both together.

Pub/Sub push has no "dead-letter now" response: any failure status is retried until `max_delivery_attempts`. To dead-letter immediately, `DeadLetter` publishes to the DLQ topic through a [Pub/Sub publisher](../pubsub/README.md) and the handler returns `202`.

## Message mapping

| `broker.Message` | Source |
| --- | --- |
| `Body` | Request body, read through `io.LimitReader(body, limit+1)` and rejected with `413` when longer than the limit. |
| `ID` | Event id from the bridge, such as `eventId`, or the Pub/Sub `message.messageId`. |
| `Attempt` | An attempt header set by the bridge (Cloudflare Queues exposes `message.attempts`), or `deliveryAttempt` from the Pub/Sub push body. Default 1. |
| `Headers` | The headers the bridge forwards, such as `traceparent`. |

When the bridge wraps the envelope in its own metadata (`version`, `source`, `environment`, `eventId`, as `sync-service` does), `decode` validates that wrapper and passes only the inner [envelope](../README.md#router-and-envelope) as `Body`. Validation failures return `400` or `422`, never `500`.

## Security

1. The endpoint is internal. Expose it only to the bridge (container-local networking, private ingress or an authenticated push subscription).
2. Authenticate every request. For a shared bearer token, require at least 32 characters, and compare SHA-256 digests of both values with `crypto/subtle.ConstantTimeCompare`, so the comparison time leaks neither content nor length. For Pub/Sub push, verify the OIDC token audience and service account instead.
3. Accept only `POST` with `Content-Type: application/json`, no query string, and a body limit. `sync-service` uses 120000 bytes on both sides of the bridge.
4. Never log the body. Log `event_id`, decision and status.

## Variables

| Variable | Default | Use |
| --- | --- | --- |
| `PUSH_PATH` | `/internal/events` | Route mounted on the HTTP server. |
| `PUSH_BEARER_TOKEN` | empty | Shared secret with the bridge, from a secret manager. Required unless OIDC is used. |
| `PUSH_MAX_BODY_BYTES` | `120000` | Body limit. Keep it equal on the bridge. |
| `PUSH_WAIT_TIMEOUT` | `5s` | How long a request waits for a free worker before answering `503`. |

The bridge request timeout must exceed `PUSH_WAIT_TIMEOUT + WORKER_HANDLER_TIMEOUT + WORKER_SETTLE_TIMEOUT`, otherwise the bridge retries messages that are still being processed.

For tests, run the [contract suite](../../../tests/testbroker/README.md) with a factory whose publisher posts through `httptest`, and add a status table test that sends one request per worker decision.
