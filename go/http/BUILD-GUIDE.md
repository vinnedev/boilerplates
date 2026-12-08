# Build a Go HTTP service from scratch

Use this guide in the target service directory. Choose a [prompt](PROMPTS.md) to describe the task and consult the [architecture map](README.md) when deciding where a file belongs.

| Step | What to build in the target project | How to verify it |
| --- | --- | --- |
| 1. Define the contract | Record the module path, service name, resources, API version, methods, paths, inputs, outputs, expected errors, and external dependencies. Identify who can access each route. | You can write a sample request and expected response for each operation. |
| 2. Prepare the project root | Initialize `go.mod`, record dependency checksums in `go.sum`, provide a sample configuration, and document how to run the service. | A fresh checkout has enough local configuration or instructions to start. [Configuration](config/README.md) |
| 3. Wire the HTTP server | In `cmd/main.go`, configure the router, global policies, v1 group, timeouts, and shutdown. Pass the version group to `routes.SetupRoutes`. | The version root responds, a termination signal shuts down the server, and unknown paths return 404. [Entry point](cmd/README.md) · [Routes](routes/README.md) |
| 4. Define the types | Model the public contract. If the operation uses persistence, define the entity's fields, column mappings, and nullability. | A version's JSON representation can evolve independently of the stored entity. [Contracts](contracts/README.md) · [Entities](domain/entities/README.md) |
| 5. Connect persistence where needed | Add the migration pair, define the resource interface, implement the repository, register it in the container, and configure the shared pool. | The operation receives a context. Reads go through the reader and writes through the writer. Applying the migrations twice changes nothing. [Repositories](domain/repositories/README.md) · [Shared clients](lib/README.md) · [Migrations](lib/migrations/README.md) |
| 6. Implement one complete operation | Create the service, controller, and routes file in the resource package. Register the resource in the chosen group. | A real request reaches the route, controller, service, and dependency, then returns the agreed response. [Services](services/README.md) · [Helpers](helpers/README.md) |
| 7. Apply policies and evolve versions | Install request logging globally. Apply authentication and authorization to groups that require them. When introducing a v2 contract, mount it alongside v1 and explicitly register its operations. | Existing v1 clients receive the published response. The two representations share the underlying business operation. [Middleware](middleware/README.md) · [Routes](routes/README.md) |
| 8. Test and document | Write helper, service, and contract tests. Document configuration, routes, and local startup. Put container and CI configuration in the target project when required. | Follow the documented steps from a fresh checkout. Record the formatting, vet, test, and build results. [Tests](tests/README.md) · [Documentation](docs/README.md) · [CI](.github/workflows/README.md) |

## Trace one request end to end

Consider a product catalog with a lookup by ID. Substitute the resource and fields from your own domain.

1. `GET /api/v1/products/7` returns a record with `id` and `name`. The v2 contract wraps the same record in `data`. An invalid ID yields 400. A valid ID with no matching record yields 404.
2. Define the public representation in `contracts/product.go` and the stored row in `domain/entities/products.entity.go`. Put the lookup interface and implementation in `domain/repositories/products/`. Expose the interface through the container's `Products` field.
3. In `services/products/`, the controller parses the path parameter and calls the lookup service. The service passes the request context to the repository. Both versions use the same query and pool.
4. Mount both version groups in `cmd/main.go` and assign resources to each in `routes/routes.go`. Register the method and relative path `/products/{id}` in `products.routes.go`.
5. In `tests/services/products/`, call the route through both versions and verify each JSON body. Also try an unsupported method and a v1-only path under v2 to catch registration in the wrong group.

## Completion criteria

Use the [best practices](../BEST-PRACTICES.md) to review errors, interfaces, and acceptance tests. Use the [style decisions](../STYLE-DECISIONS.md) to review names, context propagation, and test diagnostics.

- The tree matches the guides for the layers in use. The three resource files share a package.
- The entry point defines each version prefix once. Resources register relative paths on the group they receive.
- External dependencies, authorization, and contracts reflect the service requirements. Sensitive configuration comes from the environment.
- The earlier contract retains test coverage after v2 ships. HTTP tests verify status and response body through the router.
- The delivery report lists files created, checks run, and any behavior that still requires an unavailable environment.
