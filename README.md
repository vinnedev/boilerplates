# Boilerplates

A catalog of service boilerplates. Each one is runnable, tested code next to the guide that explains it, plus a manifest that tells a person or an LLM when to pick it, what to ask first and how to turn it into a new project.

| Boilerplate | Use it when | Start here |
| --- | --- | --- |
| [go/http](go/http/README.md) | A caller waits for the response: a versioned JSON API on `net/http` with PostgreSQL. Option: CORS for browser callers. | [Guide](go/http/README.md) · [Agent rules](go/http/AGENTS.md) |
| [go/event-worker](go/event-worker/README.md) | Work arrives as messages and is processed idempotently into PostgreSQL. Transports to choose from: AMQP (RabbitMQ, LavinMQ), Kafka, Amazon SQS, Google Pub/Sub and HTTP push through a bridge. | [Guide](go/event-worker/README.md) · [Agent rules](go/event-worker/AGENTS.md) |

Both are marked `experimental`: they pass their own checks and a project created from each one was run end to end, but neither has served production traffic yet.

Go conventions shared by every Go boilerplate: [best practices](go/BEST-PRACTICES.md) and [style decisions](go/STYLE-DECISIONS.md).

## Why code and not only guides

The parts of a service that never change between projects are also the parts that are easy to get subtly wrong: shutdown order, retry and dead-letter semantics, publisher confirms, connection pools, migrations, the container image, the CI pipeline. Those are shipped as code that compiles, passes lint, runs its tests against real dependencies and is scanned for known vulnerabilities on every change. What does change between projects (the domain, the message or route list, the transport or middleware selection) stays small, is marked as an example and is explained by the guide in the same folder.

## Creating a project

```sh
python3 scripts/catalog.py list
python3 scripts/catalog.py show go/event-worker
python3 scripts/catalog.py new go/event-worker ../billing-worker \
  --set module=github.com/acme/billing-worker \
  --set service=billing-worker \
  --option transports=amqp
```

`new` copies the boilerplate, removes the parts that belong to options that were not selected, rewrites the module path and the service name, and then runs the commands the manifest lists (for Go: `go mod tidy`, build and the short tests). It refuses to write into a path that exists, never copies `.env` files and leaves nothing behind when it fails before the copy is complete. The script uses only the Python standard library and is tested with Python 3.12.

| Command | Use |
| --- | --- |
| `list` | Every boilerplate with its kind and maturity. `--json` prints the triage questions and every manifest for a program or an LLM. |
| `show <id>` | When to use it, when to avoid it, its inputs, its options and the questions to settle before writing domain code. |
| `new <id> <destination>` | Creates the project. `--set name=value` fills an input, `--option name=a,b` selects choices, `--skip-after` skips the build and test step. |
| `validate` | Checks `catalog.json`, every manifest, every path a manifest points to and the pinned GitHub Actions. |

## Choosing with an LLM

The catalog is built to be driven by a conversation: a person describes the project, the model asks only what is still unknown and picks the boilerplate that fits. The steps are written for agents in [AGENTS.md](AGENTS.md#when-starting-a-new-project) and use three pieces of data:

1. `triage` in [catalog.json](catalog.json): questions that separate one kind of boilerplate from another, each with the reason it is asked.
2. `use_when`, `avoid_when` and `signals` in each `boilerplate.json`: how to recognize a fit, and when to say that nothing in the catalog fits.
3. `inputs`, `options` and `discovery` in each `boilerplate.json`: what the script needs, which parts are optional, and what to ask before writing domain code.

A plugin or skill for Claude or Codex only has to follow those steps. It does not need knowledge of any boilerplate built in.

## Repository layout

```
catalog.json                  list of boilerplates and the triage questions
schema/boilerplate.schema.json  shape of every manifest
scripts/catalog.py            list, show, validate, new
scripts/test_catalog.py       tests that create a project for every option
<language>/<kind>/            one boilerplate: code, READMEs, AGENTS.md, boilerplate.json
.github/workflows/check.yml   validates the catalog and builds, lints, scans and tests each boilerplate
```

## What every boilerplate guarantees

1. The language, the dependencies, the base images and the CI actions are at their latest stable versions when the boilerplate changes, images and actions are pinned by digest or commit, and Dependabot proposes updates weekly.
2. Lint reports zero issues, the vulnerability scan is clean and the tests pass with the race detector, including the tests that start real dependencies in containers.
3. The container image is built in stages, runs as a non-root user and contains only the binary.
4. Configuration comes from the environment, is validated at startup and has no credential defaults.
5. The created project carries its own README, agent rules, CI workflow and Dependabot configuration.

## Adding a boilerplate

1. Create `<language>/<kind>/` with the code, a README per folder, an `AGENTS.md` and the files a project needs to build, test and ship.
2. Write `boilerplate.json` following [the schema](schema/boilerplate.schema.json). Use an existing manifest as the model, such as [go/event-worker](go/event-worker/boilerplate.json).
3. Add the id to `boilerplates` in [catalog.json](catalog.json) and, when the new kind is not separated by the current questions, extend `triage`.
4. Add the boilerplate to the matrix in [check.yml](.github/workflows/check.yml) and to [dependabot.yml](.github/dependabot.yml).
5. Run `python3 scripts/catalog.py validate` and `python3 -m unittest scripts/test_catalog.py`. The tests create one project per option of every manifest, so a manifest that prunes too much or too little fails here.
