# tests/

The reference architecture keeps external tests in `tests/`, organized by the responsibility under test. Test files end in `_test.go` and import the resource's public API. Use table-driven cases with `t.Run` for equivalent scenarios, fakes or mocks for external boundaries, and controlled integration tests for real dependencies.

| Behavior under test | Location in the target project |
| --- | --- |
| Validation, a utility function, or an error response | [tests/helpers/](helpers/README.md) |
| An operation, service, adapter, or versioned contract | [tests/services/](services/README.md) |

From the directory containing `go.mod`, run `gofmt -l .`, `go vet ./...`, `go test -race ./...`, and `go build ./...`. The formatting check should list no files. When integration tests require a database, queue, or storage service, document how to provision it and report which scenarios actually ran.

[Build guide](../BUILD-GUIDE.md) · [Service CI](../.github/workflows/README.md) · [Architecture map](../README.md)
