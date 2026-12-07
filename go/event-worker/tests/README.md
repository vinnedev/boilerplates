# tests

External test packages, one folder per production package, as in `sync-service`. Tests use only the public API of the package under test, which keeps the API honest and avoids import cycles ([tests in a different package](https://google.github.io/styleguide/go/decisions#tests-in-a-different-package)).

| Folder | Package under test | Kind |
| --- | --- | --- |
| [broker](broker/README.md) | `services/broker` | Unit, with the [memory driver](../services/broker/memory/README.md) |
| [item](item/README.md) | `services/item` | Unit with a fake repository, integration with PostgreSQL |
| [amqp](amqp/README.md) | `services/broker/amqp` | Integration with LavinMQ or RabbitMQ |
| [testdatabase](testdatabase/README.md) | none: helper | Starts PostgreSQL and applies the migrations |
| [testbroker](testbroker/README.md) | none: helper | Transport contract suite shared by every driver |

A new domain adds `tests/<domain>/`, and a new driver adds `tests/<driver>/`. Back to the [base README](../README.md).

## Layout

1. Package name is the folder name with the `_test` suffix: `package item_test`.
2. Exception: behavior that is unexported and unreachable through the API, such as the confirm handling of a driver, is tested next to the code in the same package (`subscriber_internal_test.go`). `sync-service` does this for its consumer confirmations. Keep these files few; needing many is a sign the package hides too much.
3. Files are named after what they test: `message_test.go`, `service_test.go`, `repository_test.go`, `worker_test.go`.
4. Helpers are regular packages (`testdatabase`, `testbroker`) imported only by tests. Helper names never include `util` or `helper` ([util packages](https://google.github.io/styleguide/go/best-practices#util-packages)).

## Unit

1. Standard `testing` only, plus `github.com/google/go-cmp/cmp` for comparisons. No assertion libraries ([use package testing](https://google.github.io/styleguide/go/decisions#use-package-testing), [assertion libraries](https://google.github.io/styleguide/go/decisions#assertion-libraries)).
2. Table-driven with named cases run as subtests. Case names work as `-run` filters: short, no spaces ([subtests](https://google.github.io/styleguide/go/decisions#subtests), [table-driven tests](https://google.github.io/styleguide/go/decisions#table-driven-tests)).
3. Failure messages name the function and print got before want: `t.Errorf("ToItem(%+v) = %v, want %v", input, got, want)` ([identify the function](https://google.github.io/styleguide/go/decisions#identify-the-function), [got before want](https://google.github.io/styleguide/go/decisions#got-before-want)).
4. Compare whole values with `cmp.Diff(want, got)` and label the diff direction ([print diffs](https://google.github.io/styleguide/go/decisions#print-diffs)).
5. Check errors with `errors.Is`, never by text ([test error semantics](https://google.github.io/styleguide/go/decisions#test-error-semantics)).
6. `t.Fatal` only when the rest of the test cannot run, and never from a goroutine other than the test's ([t.Error vs. t.Fatal](https://google.github.io/styleguide/go/best-practices#terror-vs-tfatal), [goroutines](https://google.github.io/styleguide/go/best-practices#dont-call-tfatal-from-separate-goroutines)).

```go
func TestSyncMessageToItem(t *testing.T) {
	updatedAt := time.Date(2026, 12, 7, 18, 0, 0, 0, time.UTC)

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

1. Real dependencies in containers through `testcontainers-go`: PostgreSQL, and the broker of each driver (`cloudamqp/lavinmq` or `rabbitmq`, `apache/kafka` or `redpandadata/redpanda`, `localstack/localstack`, the Pub/Sub emulator).
2. Every integration test starts with `if testing.Short() { t.Skip(...) }`, so `go test -short` stays fast and needs no Docker.
3. Each test gets its own database schema or queue name, derived from `t.Name()`, so tests never share state.
4. Expensive containers start once per package in `TestMain` when they need teardown, otherwise once per test ([TestMain](https://google.github.io/styleguide/go/best-practices#when-to-use-a-custom-testmain-entrypoint)).
5. Waiting is done by polling with a deadline, never with a fixed `time.Sleep`.

## Required cases

| Area | Cases |
| --- | --- |
| Worker | ack on success, dead-letter on permanent error, retry then success, retries exhausted, panic in handler, handler timeout, malformed envelope, unknown type, shutdown with in-flight messages |
| Domain message | valid payload, each invalid field, unknown JSON fields ignored |
| Domain service | success, stale or duplicate returns `nil`, repository error is returned unchanged |
| Repository | insert, newer update applied, older update rejected, not found |
| Driver | the full [contract suite](testbroker/README.md), reconnection after the broker restarts, ack of a delivery after `Subscribe` returned |

## Commands

```sh
go test -race -short ./...
go test -race -count=1 ./...
```

The first runs unit tests only. The second runs everything and needs Docker. Both run in [CI](../.github/workflows/README.md).
