# services

Every package with behavior lives here, in two kinds that never mix.

| Kind | Folders | Knows |
| --- | --- | --- |
| Messaging infrastructure | [broker](broker/README.md) and one subpackage per transport: [amqp](broker/amqp/README.md), [kafka](broker/kafka/README.md), [sqs](broker/sqs/README.md), [pubsub](broker/pubsub/README.md), [push](broker/push/README.md), [memory](broker/memory/README.md) | Messages, deliveries and the transport SDK. Nothing about domains. Every transport subpackage has code and integration tests. |
| Domain | One package per aggregate, such as [item](item/README.md) | Entity, validation, rules and persistence. Nothing about brokers. |

Back to the [base README](../README.md).

## Names

1. Singular, lowercase package names without `_` or suffixes such as `svc` or `utils`: `item`, `user`, `transcription`. Never `util`, `common`, `helper` or `model` ([package names](https://google.github.io/styleguide/go/decisions#package-names)).
2. The package name already qualifies its identifiers, so avoid stutter: `item.Service`, `item.Repository`, `amqp.Subscriber`, not `item.ItemService` ([repetition](https://google.github.io/styleguide/go/decisions#package-vs-exported-symbol-name)).
3. Files use the fixed names described in each kind's README. A new file appears only when a responsibility fits none of the fixed ones, such as `http_client.go` for an external integration used by a single domain.

## Where an external integration goes

| Situation | Location |
| --- | --- |
| HTTP client used by one domain | `services/<domain>/http_client.go`, with the interface declared in the same package and injected into `service.go` |
| Client shared by several domains | `services/<integration>/` with `config.go`, `client.go` and `errors.go`, injected by `cmd` |
| New messaging transport | `services/broker/<driver>/`, following [docs/new-transport.md](../docs/new-transport.md) |

Every external integration has an explicit timeout and sentinel errors that the domain classifies. When the call is expensive or unstable, it also has a circuit breaker inside the client.

## URLs from messages

A message that carries a URL for the service to download (a file in object storage, a callback) is a server-side request forgery risk. `sync-service` guards its transcription downloads this way, and every new integration of this kind follows the same rules:

1. HTTPS only, no user info in the URL, default port only.
2. Host on an allowlist held in a lookup table, such as the storage domains the producer actually uses.
3. A custom `DialContext` that resolves the host and connects only to public unicast addresses, rejecting private, loopback and link-local ones, so DNS tricks cannot reach internal networks.
4. Redirects disabled (`CheckRedirect` returning `http.ErrUseLastResponse`), TLS 1.2 minimum, explicit handshake and header timeouts.
5. A maximum response size enforced with `io.LimitReader`, and a rejection when `Content-Length` already exceeds it.
6. A rejected URL is a permanent error of the domain, so the message is dead-lettered instead of retried.
