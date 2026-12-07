# Boilerplates

Markdown architecture guides for building services with an LLM. Choose the guide that matches how work enters your service. Each guide mirrors the directories the implementation will use in the target project. Under `go/`, `http/` covers request/response APIs and `event-worker/` covers services that consume messages from a broker.

| Task | Guide |
| --- | --- |
| Build a Go service that receives HTTP requests | [HTTP architecture map](go/http/README.md) |
| Build a Go service that consumes events from a broker (AMQP, Kafka, SQS, Pub/Sub, HTTP push) | [Event worker guide](go/event-worker/README.md) · [Agent rules](go/event-worker/AGENTS.md) |
| Follow an HTTP operation from its public contract to a working test | [Build guide](go/http/BUILD-GUIDE.md) |
| Create a service, add a resource, or review an implementation | [Ready-to-use prompts](go/http/PROMPTS.md) |
| Choose how v1 and v2 expose the same resource | [Route registration and versioning](go/http/routes/README.md) |
| Apply Go conventions during implementation and review | [Best practices](go/BEST-PRACTICES.md) · [Style decisions](go/STYLE-DECISIONS.md) |

## Using the catalog

Give the LLM read access to this catalog and write access to the target service directory. If it reads remote repositories, it needs access to this private repository. Start with the agent instructions, then fill in the module path, domain, operations, and destination in the creation prompt. [Agent instructions](AGENTS.md) · [Creation prompt](go/http/PROMPTS.md)

For a small change, provide the architecture map and the guides for the affected layers. For example, a change to a v2 response involves [routes](go/http/routes/README.md), [contracts](go/http/contracts/README.md), and [tests](go/http/tests/README.md).
