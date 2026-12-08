# cmd/ — process startup

**Destination files:** `cmd/main.go` and `cmd/migrate.go`, package `main`. The first argument selects a command from a lookup table: `serve` (the default), `migrate`, or `rollback`. `main` calls `run`, logs one error, and exits with status 1. Compose `serve` in this order.

1. Load `.env` when it exists, read [configuration](../config/README.md) with `config.Load()`, and initialize [logging](../lib/README.md). The server listens on `HOST`, every interface when empty, and on `PORT`, 8080 by default. The shutdown deadline comes from `GRACEFUL_SHUTDOWN_TIMEOUT`. Create the root context with `signal.NotifyContext` and connect the database with `lib.ConnectDatabase`.
2. Create the root HTTP router with `lib.NewRouter`, passing the handlers for unknown routes and unsupported methods. Register `GET /` to redirect to `/api/v1/` and the unversioned probes with `health.Probes(router)`. Wrap the router with `middleware.Chain` in this order: logging, recover, security headers, CORS origins, timeout, body limit. [Request middleware](../middleware/README.md)
3. Mount the first route group with `router.Group("/api/v1")`. The `GET /` registered in this group serves the version root. Pass the group to the [central registry](../routes/README.md).
4. To publish v2, create the sibling `/api/v2` group **on the same root router**. Keep v2 at the same level as v1. Apply the same version-root convention and pass both groups to `routes.SetupRoutes(v1, v2)`.
5. Configure `http.Server` with read-header, read, write, and idle timeouts and a header size limit. The write timeout is `REQUEST_TIMEOUT` plus a margin, so a handler always reaches its own deadline first. Open the listener, serve in one goroutine owned by `serve`, and wait for `SIGINT` or `SIGTERM`. From that moment `GET /ready` answers 503. Keep serving for `SHUTDOWN_DELAY`, which gives the platform time to stop routing to the instance, then call `Shutdown(ctx)` to let in-flight requests finish within the shutdown deadline. A second signal ends the process immediately. Close the database after the server stops.

`migrate` and `rollback` open one pool, call `lib.ApplyMigrations` or `lib.RevertMigration`, and exit. [Migrations](../lib/migrations/README.md)

**Acceptance check.** Test the root redirect, trailing slashes for both versions, a known resource, and a missing version. `tests/cmd/server_test.go` does it against the built binary, then sends `SIGTERM` and expects a clean exit. The resource and method inventory belongs in [routes/](../routes/README.md) and [services/](../services/README.md).

[Architecture map](../README.md)
