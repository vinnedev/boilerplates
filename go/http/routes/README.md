# routes/ — resources available in each version

In `routes/routes.go`, the `routes` package receives route groups from [cmd/main.go](../cmd/README.md) and delegates registration to [resource packages](../services/README.md). A route group is a `*lib.Router` created with `router.Group(prefix)`, described in the [shared infrastructure guide](../lib/README.md). The single-version reference form is `SetupRoutes(v1)`. Each `resource.Routes(v1)` call adds that package's routes to the received group.

## Adding v2

Pass both version groups to `SetupRoutes(v1, v2)` and update the bootstrap call. The table below shows registration for each contract decision.

| Decision | Registration in the aggregator | Where to implement the difference |
| --- | --- | --- |
| An operation belongs only to v1 | `resource.Routes(v1)` | The registrar declares the HTTP method and relative path. |
| All registrar routes have the same contract in both versions | Call `resource.Routes(v1)` and `resource.Routes(v2)`. | The same handler can serve both groups. |
| v2 selects other operations or changes the response | Preserve `resource.Routes(v1)` and call `resource.RoutesV2(v2)`. | The v2 registrar chooses its handlers and [contracts](../contracts/README.md). Logic and repository can be shared. |

The `<resource>.routes.go` file declares, for example, `router.HandleFunc(http.MethodGet, "/products/{id}", handleGetByID)`. The version prefix is mounted in `cmd/main.go`. To group operations within a resource, the registrar can create a relative group with `router.Group("/admin", policy)` and apply [group policies](../middleware/README.md) to it. The template registers `health.Routes(v1)`, `items.Routes(v1)`, and `items.RoutesV2(v2)`.

**Acceptance check.** The `/api/v1/products/7` and `/api/v2/products/7` URLs reach their registered contracts. A v1-only operation returns 404 under v2. An unknown version returns 404, and a wrong method on a known route returns 405. See the [test matrix](../tests/services/README.md).

[Architecture map](../README.md)
