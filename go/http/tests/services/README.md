# tests/services/

Create `tests/services/<resource>/` with files such as `<resource>_test.go` or `<resource>_service_test.go`. Choose the test boundary according to the behavior. Call the service directly to test a business rule. Send a request through the configured router to test the method, version, parameters, and status. Use an integration fixture to exercise real persistence.

## Test matrix for a contract change from v1 to v2

| Request | What to assert |
| --- | --- |
| Existing resource in v1 | The same method and URL still return the published v1 representation. |
| Same resource in v2 | The response satisfies the new contract, including field names and types. |
| Invalid ID and valid ID with no matching record | The controller distinguishes an invalid input (400) from a missing resource (404). |
| Operation exclusive to v1 requested under v2 | The route is isolated and returns 404. |
| Unknown version or unsupported method | The router returns 404 for the unknown version and 405 for the unsupported method on a known route. |
| Protected endpoint, where applicable | Missing identity and insufficient permission follow the declared access policy. |

Use the actual handler registrations when testing versioning. Include a test that reaches the prefixes mounted in `cmd/main.go`, such as an HTTP call to the running application. A test that mounts its own prefixes can pass even when the server's route configuration is wrong.

The template has both. `tests/services/items/items_test.go` runs the matrix through `routes.SetupRoutes` with a fake repository installed by `lib.UseRepositories`, which also covers storage failures and deadlines without Docker. `tests/services/items/items_integration_test.go` repeats the v1 and v2 contracts against the [built binary](../testserver/README.md) and [PostgreSQL](../testdatabase/README.md), and checks the repository adapter directly.

[Route registration](../../routes/README.md) · [Contracts](../../contracts/README.md) · [Services](../../services/README.md) · [Test suite](../README.md)
