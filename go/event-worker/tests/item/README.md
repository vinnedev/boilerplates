# tests/item

Tests of the [example domain](../../services/item/README.md). A new domain copies this folder and renames it.

| File | Kind | Covers |
| --- | --- | --- |
| `message_test.go` | Unit | `SyncMessage.ToItem` for valid payloads and each invalid field. |
| `service_test.go` | Unit | `Service.Sync` with a fake `Repository`: success, `ErrStaleItem` becomes `nil`, other errors are returned. |
| `repository_test.go` | Integration | `PostgresRepository` against PostgreSQL from [testdatabase](../testdatabase/README.md): insert, newer update applied, older update ignored, not found. |
| `flow_test.go` | Integration | Envelope published to the memory driver, real router, real service and real repository, then the row is read back. |

Back to [tests](../README.md#required-cases).

The fake repository is a small struct in `service_test.go` with fields for the values to return. It is unexported and lives in the test package, never next to the production code ([test doubles](https://google.github.io/styleguide/go/best-practices#test-double-and-helper-packages)).
