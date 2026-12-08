# Rules for agents in this service

Read the [README](README.md) and follow its reading order before creating or changing files. Every folder has a README that defines what belongs in it. When unsure where something lives, the answer is in the README of the candidate folder, not in a new folder.

1. Do not create folders outside the [service tree](README.md#service-tree). A new domain is a new `services/<domain>/` with the five files described in [services/item](services/item/README.md). A new transport is a new `services/broker/<driver>/` following [docs/new-transport.md](docs/new-transport.md).
2. Respect the [dependency graph](README.md#dependency-graph). Domains do not import the broker, the broker does not import domains, and only `cmd` wires them.
3. Every handler is idempotent. Before writing, decide which key prevents a duplicate effect, as described in [database](database/README.md#idempotent-writes).
4. Classify errors with sentinels and `errors.Is`. No retry decision depends on error text.
5. Pass `context.Context` as the first argument of every operation that does I/O, and honor cancellation.
6. No goroutine without an owner. Every goroutine starts inside an `errgroup` or a loop owned by the worker and ends with its context.
7. Log through the injected `*slog.Logger`. Never use `log.Printf`, `fmt.Println` or emojis in logs. Never log a full message body or secrets.
8. Do not write comments in code: no explanatory `//`, no `TODO`, no `FIXME`, no commented-out code. Compiler directives such as `//go:embed` are the only exception.
9. Use early returns and lookup tables. Separate each logical step of a function with a blank line.
10. Follow [docs/go-style](docs/go-style/README.md) for naming, errors, interfaces and tests, with the [house rules](docs/go-style/README.md#house-rules) taking precedence.
11. Before delivering, run `make check`, which runs `golangci-lint run ./...`, `go tool govulncheck ./...` and `go test -race -count=1 ./...` (integration tests need Docker). `make fmt` applies the formatters and `make test` runs the unit tests alone with `go test -race -short ./...`. Lint with `0 issues` is mandatory.
12. Prefer the standard library. Add a module only when the standard library has no reasonable answer, and only at its latest stable version. Keep `govulncheck` clean, and upgrade with `go get -u -t ./... && go mod tidy`.
