# docs/

In the target service, keep prerequisites, local configuration, and commands to start and test in the root README. List public routes by version with request, response, and error examples. This lets consumers know which contract they are using.

For operations, follow the `docs/LOGGING.md` convention: describe logger configuration, formats by environment, field names, and how to find a call by request ID or correlation ID. State which headers the API accepts, generates, and returns. Describe behavior the middleware actually implements.

If the service runs in a container, document the port it listens on, the port exposed to the host, its local dependencies, and how to shut it down. Keep the README and API examples synchronized with contract tests.

[Middleware](../middleware/README.md) · [Shared infrastructure](../lib/README.md) · [Tests](../tests/README.md) · [Map](../README.md)
