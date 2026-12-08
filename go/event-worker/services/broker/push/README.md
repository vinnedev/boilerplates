# services/broker/push

Driver for transports that push each message to the service over HTTP instead of letting it pull: a Cloudflare Queues consumer Worker forwarding to a container, or any bridge that calls an endpoint per message. Google Pub/Sub push subscriptions do not speak this protocol as is and need the adapter described in [bridge guidance](#bridge-guidance). The upstream owns retries and dead-lettering, and the HTTP status code is the settlement.

`sync-service` runs this shape in production as its `cloudflare` transport: a Worker consumes the queue, posts each event to `/internal/sync/events` with a bearer token, and maps the response status to `ack`, dead-letter or `retry`.

| File | Responsibility |
| --- | --- |
| `config.go` | `Config`, `DefaultConfig()` and `Validate()`: path, bearer token, body limit and wait timeout. |
| `subscriber.go` | `Subscriber` implementing `broker.Subscriber`, `http.Handler`, `Path()`, `Ping` and `Close`. Header names, authentication, request checks and the mapping to `broker.Message`. |
| `delivery.go` | `broker.Delivery` whose `Ack`, `Retry` and `DeadLetter` hand a status back to the waiting HTTP request. |

Back to [services/broker](../README.md#transport-semantics-map). Mounted on the HTTP server in [cmd](../../../cmd/README.md#http-server) as `POST <PUSH_PATH>`, because the subscriber has a `Path()` method. Tests in [tests/push](../../../tests/push/README.md).

## How it fits the contract

The HTTP handler does not process the message itself. It turns the request into a `Delivery`, sends it to the same worker channel the pull drivers use, and waits for the worker to settle it. Concurrency limits, timeouts, panic recovery, classification and logging stay in the [worker](../README.md#worker), unchanged.

```go
func (s *Subscriber) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Cache-Control", "no-store")

	if status := s.reject(request); status != 0 {
		writer.WriteHeader(status)

		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(writer, request.Body, s.config.MaxBodyBytes))
	if err != nil {
		writer.WriteHeader(readFailureStatus(err))

		return
	}

	current := newDelivery(toMessage(request, body))

	if !s.handOff(request.Context(), current) {
		writeDecision(writer, decision{status: http.StatusServiceUnavailable, retryAfter: time.Second})

		return
	}

	select {
	case result := <-current.settled:
		writeDecision(writer, result)
	case <-request.Context().Done():
	}
}
```

1. `reject` checks, in order: method `POST` (`405`), bearer token (`401`), media type `application/json` (`415`), and no query string (`400`).
2. The body is read through `http.MaxBytesReader`. A body over `PUSH_MAX_BODY_BYTES` answers `413`, any other read error `400`.
3. `handOff` sends the delivery to the worker channel and waits at most `PUSH_WAIT_TIMEOUT`. When no worker takes it in time, when the subscription is stopping or not started, or when the caller gave up, the request answers `503` with `Retry-After: 1`.
4. Once a worker holds the delivery, the request waits for the settlement with no timeout of its own: the worker handler and settle timeouts bound it. If the caller disconnects first, nothing is written and the worker still settles into the buffered `settled` channel.

`Subscribe(ctx, deliveries)` stores the channel and blocks until the context is cancelled. When it is cancelled, it closes `stopped`, which releases every request waiting in `handOff`, and then takes the write lock to clear the channel. `handOff` sends while holding the read lock, so `Subscribe` returns only after every send has finished or given up, and the worker can close the channel without any request sending on it afterwards. A second `Subscribe` while one runs returns `ErrAlreadySubscribed`.

`Ping` always returns `nil`: the driver has no upstream connection to check, and the route itself answers `503` with `Retry-After` while no worker is subscribed, which is the case in [standby](../../../cmd/README.md#standby-mode). `Subscribed()` reports whether a `Subscribe` is running. `Close` has nothing to release and returns `nil`.

## Status table

| Outcome | Status |
| --- | --- |
| `Ack` | `202 Accepted` |
| `Retry(delay)` | `503 Service Unavailable` with `Retry-After` in whole seconds, rounded up (1.5s becomes `2`) |
| `DeadLetter(reason)` | `422 Unprocessable Entity`. The reason is not sent: the worker log carries it. |
| No worker free within `PUSH_WAIT_TIMEOUT`, or no subscription | `503` with `Retry-After: 1` |
| Method other than `POST` | `405 Method Not Allowed` |
| Missing or wrong bearer token | `401 Unauthorized` |
| `Content-Type` other than `application/json` | `415 Unsupported Media Type` |
| Query string present | `400 Bad Request` |
| Body over `PUSH_MAX_BODY_BYTES` | `413 Request Entity Too Large` |
| Body read error | `400 Bad Request` |

Every answer carries `Cache-Control: no-store`. A second settlement of the same delivery returns `ErrAlreadySettled` and changes nothing. The `cmd` mux registers the route for `POST` only, so another method on the path gets the mux `405` before reaching the driver.

## Message mapping

The request body is the [envelope](../README.md#router-and-envelope), unchanged. The bridge sends the same JSON a pull transport would carry.

| `broker.Message` | Source |
| --- | --- |
| `Body` | Request body. |
| `ID` | `X-Message-Id` header. Empty when absent. |
| `Key` | `X-Message-Key` header. Empty when absent. |
| `Attempt` | `X-Attempt` header as an integer, minimum 1. Missing or malformed means 1. |
| `Headers` | Only `traceparent` and `tracestate`, when present. Every other request header is dropped. |
| `Timestamp` | Time the request arrived, in UTC. |

The header names are exported as `HeaderMessageID`, `HeaderMessageKey` and `HeaderAttempt` for bridges and tests written in Go.

A bridge that wraps the envelope in its own metadata (`version`, `source`, `environment`, `eventId`, as `sync-service` does) is an extension point the service adds in `toMessage`: validate the wrapper there, pass only the inner envelope as `Body`, and answer `400` for an invalid wrapper. The template accepts the bare envelope only.

## Security

1. The endpoint is internal. Expose it only to the bridge (container-local networking, private ingress or an authenticated push subscription).
2. The bearer token is mandatory: `Validate` rejects a `PUSH_BEARER_TOKEN` shorter than 32 characters, so the driver never starts without one. The subscriber keeps the SHA-256 digest of the token, hashes the presented token, and compares the two digests with `crypto/subtle.ConstantTimeCompare`, so the comparison time leaks neither content nor length. Only `Authorization: Bearer <token>` is accepted.
3. Only `POST` with `Content-Type: application/json`, no query string, and a body limit. `sync-service` uses 120000 bytes on both sides of the bridge.
4. The driver never logs the body or the headers. The worker logs `message_id`, `attempt` and `outcome`.

## Variables

| Variable | Default | Use |
| --- | --- | --- |
| `PUSH_PATH` | `/internal/events` | Route mounted on the HTTP server. Must start with `/` and hold no spaces or braces. |
| `PUSH_BEARER_TOKEN` | empty | Shared secret with the bridge, from a secret manager. Required, at least 32 characters. `.env.example` leaves it empty, so set it before running with `BROKER_DRIVER=push`. |
| `PUSH_MAX_BODY_BYTES` | `120000` | Positive body limit. Keep it equal on the bridge. |
| `PUSH_WAIT_TIMEOUT` | `5s` | Positive and at most `10s`. How long a request waits for a free worker before answering `503`. |

`Validate()` returns `ErrInvalidConfig` for any rule above. The bridge request timeout must exceed `PUSH_WAIT_TIMEOUT + WORKER_HANDLER_TIMEOUT + WORKER_SETTLE_TIMEOUT`, otherwise the bridge retries messages that are still being processed. The HTTP server `WriteTimeout` is `WORKER_HANDLER_TIMEOUT + WORKER_SETTLE_TIMEOUT + 15s`, and `Validate` caps `PUSH_WAIT_TIMEOUT` at 10 seconds so the wait always fits inside that margin.

## Bridge guidance

Everything below is guidance for the bridge the platform needs. None of it is code in this template.

| Driver answer | Cloudflare Queues consumer Worker | Pub/Sub push subscription |
| --- | --- | --- |
| `202` | `message.ack()` | Success status: acknowledged. |
| `503` with `Retry-After` | `message.retry({ delaySeconds })` with the header value | Redelivered by the subscription retry policy. `Retry-After` is ignored. |
| `422` | Send to the dead-letter queue, then `message.ack()` | Treated as a failure and redelivered until `max_delivery_attempts`. |
| `400`, `413`, `415` | Send to the dead-letter queue: retrying cannot fix the request. | Redelivered until the dead letter policy limit. |
| `401` | Alert: the token is wrong on one side. | Redelivered until the dead letter policy limit. |

1. Cloudflare Queues: the Worker posts each `message.body` as the envelope, sets `X-Message-Id` from `message.id`, `X-Attempt` from `message.attempts`, and forwards `traceparent` when it has one.
2. Pub/Sub push: the push body wraps the payload as base64 in `message.data`, with `deliveryAttempt` beside it and no bearer token of this kind. Using it directly means adding the unwrapping in `toMessage` and verifying the Pub/Sub OIDC token audience and service account instead of `PUSH_BEARER_TOKEN`. Pub/Sub push has no "dead-letter now" response: to dead-letter at once, `DeadLetter` would publish to the DLQ topic through a [Pub/Sub publisher](../pubsub/README.md) and the request would answer `202`.
