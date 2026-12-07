# .github/workflows/

In the target project, keep workflows for the HTTP service here. The reference has Go and security validation on pull requests and separate development and production automation. Keep code verification separate from service publication.

**Validation.** Configure the Go version from the module, check formatting, and run vet, tests, and build in the `go.mod` directory. If a database, broker, or another external dependency is integrated, provision a test instance or a substitute appropriate to the scenario. HTTP tests for each version must exercise the binary or the real handler.

**Publication.** When a deployment target is defined, document the branch or event, image build, registry, environment, and source of that service's credentials. Workflow, provider, and environment names depend on the requested infrastructure. A v2 change can be delivered in the same binary that continues to serve v1.

[Tests](../../tests/README.md) · [Operational documentation](../../docs/README.md) · [Map](../../README.md)
