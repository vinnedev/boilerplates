# Go HTTP Service Style Guide

Use this map to build an HTTP service in another directory. Each link opens the guide for its corresponding folder. The tree below shows where to create each file in the target service. Include the layers its requirements call for. Start with the [build guide](BUILD-GUIDE.md) or copy one of the [prompts](PROMPTS.md).

## Responsibility map

| Folder | Decision it owns |
| --- | --- |
| [cmd/](cmd/README.md) | Server startup, global middleware, version prefixes, and shutdown. |
| [config/](config/README.md) | Environment, defaults, and client configuration. |
| [routes/](routes/README.md) | Which resources each version exposes. |
| [services/](services/README.md) | HTTP method and relative path, HTTP controller, and business operation grouped by resource. |
| [contracts/](contracts/README.md) | Public representation of requests, responses, states, and events. |
| [domain/entities/](domain/entities/README.md) | Persisted representation and field-to-column mapping. |
| [domain/repositories/](domain/repositories/README.md) | Interfaces, database access per resource, and container composition. |
| [lib/](lib/README.md) | Shared database access and clients, logger, and container construction. |
| [middleware/](middleware/README.md) | Cross-cutting and route-group policies. |
| [helpers/](helpers/README.md) | Reusable responses, validation, and utilities. |
| [tests/](tests/README.md) | External suites by responsibility, v1/v2 contracts, and integration. |
| [certs/](certs/README.md) · [docs/](docs/README.md) · [.github/workflows/](.github/workflows/README.md) | TLS trust when needed, service operations, and CI. |

## Expected destination tree

```text
.
├── go.mod
├── go.sum
├── README.md
├── .env.sample
├── .gitignore
├── cmd/main.go
├── config/{dotenv.go,env.go}
├── routes/routes.go
├── services/<resource>/
│   ├── <resource>.routes.go
│   ├── <resource>.controller.go
│   └── <resource>.service.go
├── contracts/<contract>.go
├── domain/
│   ├── entities/<resource>.entity.go
│   └── repositories/
│       ├── repositories.go
│       └── <resource>/{<resource>.interface.go,<resource>.repository.go}
├── lib/{logger.go,database.go}
├── middleware/logging.go
├── helpers/{utils.go,validations.go}
├── tests/
│   ├── helpers/<utility>_test.go
│   └── services/<resource>/<resource>_test.go
└── docs/LOGGING.md
```

Replace `<resource>` with the domain name and `<contract>` with the contract subject. Brace notation groups sibling files. The example describes an HTTP service with database persistence. When container packaging is required, add the container build and composition files at the root. Add certificates and workflows according to the environment. Each catalog folder contains instructions for composing this tree.

## How the code connects

**At startup**, `cmd/main.go` creates the root HTTP router and mounts each version group. The reference mounts `/api/v1` and calls `routes.SetupRoutes(v1)`. To expose two versions, also mount `/api/v2` as a sibling group and pass both to `SetupRoutes(v1, v2)`. The aggregator calls each resource registrar in the groups that must expose it. The [routes guide](routes/README.md) covers identical, changed, and version-exclusive contract cases.

**When handling a request**, the `<resource>.controller.go` handler parses input, calls the operation in `<resource>.service.go`, and translates the result into the HTTP contract. When the operation uses a database, it gets the resource interface from the container returned by `lib.Repositories()`. The adapter queries the database using the received context and returns the entity or error.

**When composing persistence**, `lib/database.go` provides reader and writer connections to `repositories.New(opts Options)`. That constructor instantiates each implementation with `NewRepository(writer, reader)` and fills a typed field in `repositories.Container`. The controller and router do not know about database access. Another HTTP representation of the same resource can reuse the complete operation.

## Writing conventions

For implementation decisions, consult the [Google best practices applied to the service](../BEST-PRACTICES.md) and [style decisions with local conventions](../STYLE-DECISIONS.md).

- Use English resource packages, `snake_case` for compound directories, and role suffixes after a dot in filenames. For example, package `purchase_orders` can contain `purchase_orders.controller.go`.
- Export values called by another package, such as `Routes`, `New`, and public operations. Prefer private `handle<Operation>` handlers and a private `repository` database implementation.
- Validate at boundaries, return early on errors, and keep the success path readable. Pass the calling context to I/O and preserve Go causes that callers need to distinguish. Use concrete types for contracts and entities with corresponding tags.
- Keep files in UTF-8 and code self-documenting. Record operational decisions in Markdown and use `gofmt` on generated code.
- Add authorization policies, queues, and other adapters according to the new domain requirements. Layer guides record observed variations to inform that choice.

[Implement step by step](BUILD-GUIDE.md) · [Ask an LLM to create or review](PROMPTS.md)
