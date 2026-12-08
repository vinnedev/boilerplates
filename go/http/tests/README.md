# tests/

The reference architecture keeps external tests in `tests/`, organized by the responsibility under test. Test files end in `_test.go` and import the resource's public API. Use table-driven cases with `t.Run` for equivalent scenarios, fakes or mocks for external boundaries, and controlled integration tests for real dependencies.

| Behavior under test | Location in the target project |
| --- | --- |
| Validation, a utility function, or an error response | [tests/helpers/](helpers/README.md) |
| An operation, service, adapter, or versioned contract | [tests/services/](services/README.md) |
| Environment precedence and invalid configuration | `tests/config/` |
| Route groups, logger, pools, and migration replay | `tests/lib/` |
| Each request policy | `tests/middleware/` |
| Startup, version prefixes, probes, commands, and shutdown of the built binary | `tests/cmd/` |
| PostgreSQL for integration tests | [tests/testdatabase/](testdatabase/README.md) |
| The service binary for integration tests | [tests/testserver/](testserver/README.md) |

Tests use the standard `testing` package and `github.com/google/go-cmp/cmp`, with no assertion library. Failure messages name the function and print the value received before the value expected.

From the directory containing `go.mod`, run `golangci-lint fmt ./...`, `golangci-lint run ./...`, `go test -race -short ./...`, `go test -race -count=1 ./...`, and `go build ./...`. The lint run should report `0 issues`. The `-short` run skips every test that needs Docker. The full run starts PostgreSQL with `testcontainers-go`, builds the binary, and needs Docker. When integration tests require a database, queue, or storage service, document how to provision it and report which scenarios actually ran.

[Build guide](../BUILD-GUIDE.md) · [Service CI](../.github/workflows/README.md) · [Architecture map](../README.md)
