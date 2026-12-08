# tests/item

Tests of the [example domain](../../services/item/README.md). A new domain copies this folder and renames it.

| File | Kind | Covers |
| --- | --- | --- |
| `message_test.go` | Unit | `SyncMessage.ToItem` for a valid payload, trimming and UTC normalization, a 200-character multi-byte name accepted, and each invalid field: missing or over 128 bytes id, blank or over 200 characters name, control characters in id or name, negative price, missing `updated_at` and `updated_at` an hour in the future. `IsPermanent` for direct, wrapped, stale, unrelated and `nil` errors. |
| `service_test.go` | Unit | `Service.Sync` with a fake `Repository`: success, `ErrStaleItem` becomes `nil`, other errors are returned, and an invalid message never reaches the repository. |
| `repository_test.go` | Integration | `PostgresRepository` against PostgreSQL from [testdatabase](../testdatabase/README.md): not found before insert, insert, same version stale, newer update applied, older update rejected. |
| `flow_test.go` | Integration | Two copies of a valid envelope and one invalid envelope built with `broker.Encode`, published to the memory driver and run through the real router, worker, service and repository. Both copies are acked, the invalid one is dead-lettered, and the row is read back. |

Back to [tests](../README.md#required-cases).

The fake repository is a small struct in `service_test.go` that records upserts and returns a configured error. It is unexported and lives in the test package, never next to the production code ([test doubles](https://google.github.io/styleguide/go/best-practices#test-double-and-helper-packages)).
