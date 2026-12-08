# tests

External test packages, one folder per production package, as in `sync-service`. Tests use only the public API of the package under test, which keeps the API honest and avoids import cycles ([tests in a different package](https://google.github.io/styleguide/go/decisions#tests-in-a-different-package)).

| Folder | Package under test | Kind |
| --- | --- | --- |
| [broker](broker/README.md) | `services/broker` | Unit, with the [memory driver](../services/broker/memory/README.md) |
| [item](item/README.md) | `services/item` | Unit with a fake repository, integration with PostgreSQL |
| [amqp](amqp/README.md) | `services/broker/amqp` | Integration with RabbitMQ or LavinMQ |
| [kafka](kafka/README.md) | `services/broker/kafka` | Unit for `Config` and the offset tracker, integration with Apache Kafka |
| [pubsub](pubsub/README.md) | `services/broker/pubsub` | Unit for `Config`, integration with the Pub/Sub emulator |
| [push](push/README.md) | `services/broker/push` | Unit over HTTP with `httptest`, no containers |
| [sqs](sqs/README.md) | `services/broker/sqs` | Unit for `Config`, integration with ElasticMQ |
| [memory](memory/README.md) | `services/broker/memory` | Unit: the contract suite against the in-memory driver |
| `database` | `database` | Unit for `Config`, including the explicit `sslmode`, integration for `ApplyMigrations` with PostgreSQL |
| `config` | `config` | Unit for the environment readers and `LoadDotenv`, including a syntax error that must not echo the file |
| [testdatabase](testdatabase/README.md) | none: helper | Starts PostgreSQL and applies the migrations |
| [testbroker](testbroker/README.md) | none: helper | Transport contract suite shared by every driver |

`cmd` is a `main` package, which cannot be imported, so its tests live next to it in `cmd/http_test.go`: readiness, readiness results shared between probes, routes, the driver registry, the command table, an unknown `LOG_LEVEL` and `loadSettings`. See [cmd](../cmd/README.md).

A new domain adds `tests/<domain>/`, and a new driver adds `tests/<driver>/`. Back to the [base README](../README.md).

## Layout

1. Package name is the folder name with the `_test` suffix: `package item_test`.
2. Exception: code that cannot be imported, such as `package main` in `cmd`, or behavior that is unexported and unreachable through the API, is tested next to the code in the same package. `cmd/http_test.go` is the only such file in the template. Keep these files few; needing many is a sign the package hides too much.
3. Files are named after what they test: `message_test.go`, `service_test.go`, `repository_test.go`, `worker_test.go`.
4. Helpers are regular packages (`testdatabase`, `testbroker`) imported only by tests. Their code lives in non-test files so other test packages can import them. Helper names never include `util` or `helper` ([util packages](https://google.github.io/styleguide/go/best-practices#util-packages)).

## Unit

1. Standard `testing` only, plus `github.com/google/go-cmp/cmp` for comparisons. No assertion libraries ([use package testing](https://google.github.io/styleguide/go/decisions#use-package-testing), [assertion libraries](https://google.github.io/styleguide/go/decisions#assertion-libraries)).
2. Table-driven with named cases run as subtests. Case names work as `-run` filters: short, no spaces ([subtests](https://google.github.io/styleguide/go/decisions#subtests), [table-driven tests](https://google.github.io/styleguide/go/decisions#table-driven-tests)).
3. Failure messages name the function and print got before want: `t.Errorf("ToItem(%+v) = %v, want %v", input, got, want)` ([identify the function](https://google.github.io/styleguide/go/decisions#identify-the-function), [got before want](https://google.github.io/styleguide/go/decisions#got-before-want)).
4. Compare whole values with `cmp.Diff(want, got)` and label the diff direction ([print diffs](https://google.github.io/styleguide/go/decisions#print-diffs)).
5. Check errors with `errors.Is`, never by text ([test error semantics](https://google.github.io/styleguide/go/decisions#test-error-semantics)).
6. `t.Fatal` only when the rest of the test cannot run, and never from a goroutine other than the test's ([t.Error vs. t.Fatal](https://google.github.io/styleguide/go/best-practices#terror-vs-tfatal), [goroutines](https://google.github.io/styleguide/go/best-practices#dont-call-tfatal-from-separate-goroutines)).

```go
var updatedAt = time.Date(2026, 12, 7, 18, 0, 0, 0, time.UTC)

func TestSyncMessageToItem(t *testing.T) {
	tests := []struct {
		name    string
		message item.SyncMessage
		want    item.Item
		wantErr error
	}{
		{
			name:    "valid",
			message: item.SyncMessage{ID: "sku-1", Name: "Mug", PriceCents: 4990, UpdatedAt: updatedAt},
			want:    item.Item{ID: "sku-1", Name: "Mug", PriceCents: 4990, UpdatedAt: updatedAt},
		},
		{
			name:    "missing_id",
			message: item.SyncMessage{Name: "Mug", UpdatedAt: updatedAt},
			wantErr: item.ErrInvalidItem,
		},
		{
			name:    "updated_at_far_in_the_future",
			message: item.SyncMessage{ID: "sku-1", Name: "Mug", UpdatedAt: time.Now().Add(time.Hour)},
			wantErr: item.ErrInvalidItem,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.message.ToItem()
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("ToItem() error = %v, want %v", err, tt.wantErr)
			}

			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("ToItem() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
```

## Integration

1. Real dependencies in containers through `testcontainers-go`, the same images as the compose files:

| Dependency | Default image | Override |
| --- | --- | --- |
| PostgreSQL, from [testdatabase](testdatabase/README.md) | `postgres:18-alpine`, pinned by digest | none |
| AMQP | `rabbitmq:4-management-alpine` | `AMQP_TEST_IMAGE`, such as `cloudamqp/lavinmq:2.12.1` |
| Kafka | `apache/kafka:4.4.0` | `KAFKA_TEST_IMAGE` |
| SQS | `softwaremill/elasticmq-native:1.7.1` | `SQS_TEST_IMAGE` |
| Pub/Sub | The Google Cloud CLI emulator image, `gcr.io/google.com/cloudsdktool/google-cloud-cli:594.0.1-emulators`, pinned by digest | `PUBSUB_TEST_IMAGE` |

2. Every integration test skips under `-short`, through `testdatabase.StartEmpty` or the `requireBroker` or `requireEmulator` helper of the driver folder, so `go test -short` stays fast and needs no Docker.
3. Each test gets its own database container or its own queue name derived from `t.Name()`, so tests never share state.
4. Expensive containers start once per package in `TestMain` when the tests of the package share them, as every driver folder does with its broker or emulator. PostgreSQL starts once per test ([TestMain](https://google.github.io/styleguide/go/best-practices#when-to-use-a-custom-testmain-entrypoint)).
5. Waiting is done by polling with a deadline or by receiving from a channel with a timeout, never with a fixed `time.Sleep` as the synchronization.

## Required cases

| Area | Cases |
| --- | --- |
| Worker | ack on success, dead-letter on permanent and classified errors, retry then success, retries exhausted, panic in handler, handler timeout, shutdown with in-flight messages, concurrency limit, subscriber error returned by `Run` |
| Router | routing by type, malformed envelope, unknown or missing type, invalid payload, handler error returned, `EnvelopeRoute`, `Encode` |
| Domain message | valid payload, each invalid field, id over 128 bytes, control characters in id or name, a multi-byte name counted in characters, `updated_at` more than 5 minutes ahead, normalization of text and time |
| Domain service | success, stale or duplicate returns `nil`, repository error is returned unchanged, invalid message never reaches the repository |
| Repository | insert, same version is stale, newer update applied, older update rejected, not found |
| Driver | the full [contract suite](testbroker/README.md), config validation, and the driver's own semantics: reconnection, the dead-letter queue, an unroutable retry that keeps the message, a publish to an unbound key that fails, routing headers dropped on forward and a URL never echoed by `Validate` for AMQP; the cases listed in [kafka](kafka/README.md), [sqs](sqs/README.md) and [pubsub](pubsub/README.md); the status per decision and the rejected requests for push; cancel with a full queue for memory |
| Migrations | parallel and repeated runs apply each version once |
| Configuration | database URL with an explicit `sslmode`, `.env` syntax error that does not echo the file, unknown `LOG_LEVEL`, readiness probes shared between requests |

## Commands

```sh
make test
make test-all
```

`make test` runs `go test -race -short ./...`: unit tests only, no Docker. `make test-all` runs `go test -race -count=1 ./...`: everything, with containers. `make check` runs `test-all` after lint and `govulncheck`, and the `test` job in [CI](../.github/workflows/README.md) runs the same command as `test-all`.
