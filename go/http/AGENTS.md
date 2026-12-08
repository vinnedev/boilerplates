# Rules for agents in this service

Read the [README](README.md) and the [build guide](BUILD-GUIDE.md) before creating or changing files. Every folder has a README that defines what belongs in it. When unsure where something lives, the answer is in the README of the candidate folder, not in a new folder.

1. Do not create folders outside the [destination tree](README.md#expected-destination-tree). A new resource is a new `services/<resource>/` with its routes, controller, and service files, a contract in `contracts/`, and, when it persists data, an entity, a repository package, a container field, and a migration pair.
2. Respect the layer boundaries in the [services guide](services/README.md). The controller issues no database statement, the service does not know `http.ResponseWriter`, and the repository builds no HTTP status.
3. Register every route through `routes.SetupRoutes` on the version group that must expose it. Keep the published v1 contract and its tests when adding v2, as the [routes guide](routes/README.md) describes.
4. Validate at the boundary. Decode bodies with `helpers.DecodeJSON`, parse path and query values with the [helpers](helpers/README.md), and answer errors with `helpers.RespondFailure` so no internal detail reaches the client.
5. Use parameters in every SQL statement. Order and limit every collection query. Change the schema only through a new [migration pair](lib/migrations/README.md).
6. Classify errors with sentinels and `errors.Is` or `errors.As`. No decision depends on error text. Wrap with `fmt.Errorf("operation: %w", err)`.
7. Pass `context.Context` as the first argument of every operation that does I/O, and honor cancellation.
8. No goroutine without an owner and an exit. No package-level state changes after startup.
9. Log through `log/slog` with the request context. Never log a request body, a query string, a header value, or a secret.
10. Do not write comments in code: no explanatory `//`, no `TODO`, no `FIXME`, no commented-out code. Compiler directives such as `//go:embed` are the only exception. This also applies to SQL, YAML, the Dockerfile, and the Makefile.
11. Use early returns and lookup tables. Separate each logical step of a function with a blank line.
12. Follow the [best practices](../BEST-PRACTICES.md) and [style decisions](../STYLE-DECISIONS.md) for naming, errors, interfaces, and tests, with the conventions of this guide taking precedence.
13. Add a dependency only when the standard library cannot do the job, at its latest release, and run `make vuln` afterwards.
14. Before delivering, run `golangci-lint fmt ./...`, `golangci-lint run ./...`, `go test -race -short ./...`, `go test -race -count=1 ./...`, and `make vuln`. Lint with `0 issues` is mandatory. Report which checks ran.
