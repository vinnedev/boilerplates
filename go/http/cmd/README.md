# cmd/ — process startup

**Destination file:** `cmd/main.go`, package `main`. Compose the service in this order.

1. Read [configuration](../config/README.md) and initialize [logging](../lib/README.md). Set the port and shutdown deadline. The reference uses 8080 as the default port and accepts the `-graceful-timeout` flag.
2. Create the root HTTP router, configure unknown-route handling, CORS origins, and [request middleware](../middleware/README.md). Register `GET /` to redirect to `/api/v1/`.
3. Mount the first route group under `/api/v1`. The `GET /` registered in this group serves the version root. Pass the group to the [central registry](../routes/README.md).
4. To publish v2, create the sibling `/api/v2` group **on the same root router**. Keep v2 at the same level as v1. Apply the same version-root convention and pass both groups to `routes.SetupRoutes(v1, v2)`.
5. Configure `http.Server` with read, write, and idle timeouts. Start the listener, wait for `SIGINT` or `SIGTERM`, and call `Shutdown(ctx)` to let in-flight requests finish within the shutdown deadline.

**Acceptance check.** Test the root redirect, trailing slashes for both versions, a known resource, and a missing version. The resource and method inventory belongs in [routes/](../routes/README.md) and [services/](../services/README.md).

[Architecture map](../README.md)
