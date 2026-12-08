# Services

Return to the [module architecture](../README.md). Also see [contracts](../contracts/README.md), [entities](../domain/entities/README.md), [repositories](../domain/repositories/README.md), [middleware](../middleware/README.md), and [tests](../tests/README.md).

## Layer role

`services/<resource>` is the resource transport and use-case boundary. It translates HTTP into an operation and does not construct database connections. Data dependencies come from `lib.Repositories()`, which returns the container defined in `domain/repositories`.

## Files and visibility

For the reference's prevailing form, use `services/<resource>/<resource>.routes.go`, `services/<resource>/<resource>.controller.go`, and `services/<resource>/<resource>.service.go`, all in the same `<resource>` package.

- `<resource>.routes.go` exports `Routes(router)` and only registers method, path, and handler.
- `<resource>.controller.go` keeps private HTTP handlers following the `handle<Operation>` pattern. A handler validates path parameters, query values, and the request body. It calls the service, selects a status, and writes the JSON response using the helper. A `failures` table maps each service error to a status and a public message, and `helpers.RespondFailure` answers everything else with a fixed 500 after logging the cause.
- `<resource>.service.go` contains the application operation. Export it when other packages need to call it. The controller can call private functions from the same package. Database, network, or queue operations accept `context.Context`. They apply a bounded deadline derived from the received context and preserve error causes. The service re-exports the repository sentinels it lets through, such as `ErrNotFound`, so callers match them with `errors.Is` without importing the repository.

The reference also contains the `services/<resource>/routes.go`, `handlers.go`, and `service.go` variation, used for a grouped resource. Another variation is `<resource>.interface.go` next to the controller, routes, and service to encapsulate an external integration. A webhook can also retain its local payload in `<resource>.entity.go` when that type is exclusive to the flow. Preserve one of these forms per resource. Do not mix both schemes without a real need.

## Registration and flow

The central registrar calls `services/<resource>.Routes` through `routes.SetupRoutes`. For an integration without persistence, the service can call a dedicated adapter directly. The expected flow is route → controller → service → `lib.Repositories()` → container interface → database adapter → controller → response helper.

The controller must not issue database statements. The service must not know `http.ResponseWriter`. The repository must not construct HTTP statuses. Public contracts belong in `contracts`. Storage-mapped models belong in `domain/entities`.

## Route groups and scoped middleware

When a resource needs authorization or its own resilience policy, its `Routes` can create a route group with a path prefix. The observed variation applies authentication, idempotency, and combined resilience in that order before registering the resource endpoints. This order is specific to protected resources. Public routes, such as health, must not inherit this policy without a requirement.

Optional storage, queue, webhook, or flag integrations live in a dedicated service or adapter package and receive configuration at the boundary. Do not make a concrete provider mandatory through directory structure.

## Evolution to v2

`Routes(router)` represents v1 registration. For an incompatible change, add `RoutesV2(router)` in the same package and register it on the sibling route group through `routes.SetupRoutes(v1, v2)`. Keep controllers and services consolidated: extract a shared internal operation and limit the public-shape difference to small handlers or transformers.

Do not create `services/v1` or `services/v2`. A route exists only in the version that registers it. If the v2 response requires another shape, connect it to the [sibling contract](../contracts/README.md) without duplicating the use case or repository.

## Expected failures

Missing input, invalid format, and limit-rule violations return a client error. A missing record is distinct from storage unavailability. Context cancellation or expiration must retain its cause so the controller can choose the appropriate response. Integration failures must be logged with safe context and must never expose a secret, token, or connection string to the client.
