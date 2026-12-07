# Go style

Language-level rules for this base come from the [Google Go Style Guide](https://google.github.io/styleguide/go/). The two files in this folder index its supporting documents section by section, link to each original anchor, paraphrase the rule and say how it applies here.

| File | Source | Status at Google |
| --- | --- | --- |
| [decisions.md](decisions.md) | [Go Style Decisions](https://google.github.io/styleguide/go/decisions) | Normative but not canonical: subordinate to the core [style guide](https://google.github.io/styleguide/go/guide), which wins on conflict. |
| [best-practices.md](best-practices.md) | [Go Style Best Practices](https://google.github.io/styleguide/go/best-practices) | Neither normative nor canonical: guidance for common situations, often with tradeoffs. |

Read the original when a rule matters for a decision. The summaries here are a map, not a replacement, and the original may change after this index was written.

Back to [docs](../README.md) or to the [base README](../../README.md).

## Precedence

1. [House rules](#house-rules) below.
2. The service-level rules in this base's READMEs.
3. The core [Google Go Style Guide](https://google.github.io/styleguide/go/guide).
4. [Decisions](decisions.md).
5. [Best practices](best-practices.md).

## House rules

These rules intentionally differ from Google's. Everything else in the Google guide applies as written.

| Google says | This base does | Why |
| --- | --- | --- |
| Exported names need [doc comments](https://google.github.io/styleguide/go/decisions#doc-comments), packages need [package comments](https://google.github.io/styleguide/go/decisions#package-comments), and [documentation conventions](https://google.github.io/styleguide/go/best-practices#documentation) apply | No comments in code. Names carry the intent, and contracts, edge cases and concurrency notes go into the folder README | The service is an application, not a published library, and the READMEs are the documentation an agent reads first. Revisit this rule if a package is ever published for other modules to import. |
| Discarding an error with `_` needs a comment explaining why ([handle errors](https://google.github.io/styleguide/go/decisions#handle-errors)) | Each `_ =` is justified in the folder README, as in the [AMQP driver](../../services/broker/amqp/README.md#retry-and-deadletter) | Same no-comment rule |
| Google's internal `log` with `log.Exit` and `log.Fatal` ([logging](https://google.github.io/styleguide/go/decisions#logging), [don't panic](https://google.github.io/styleguide/go/decisions#dont-panic)) | `log/slog` with a JSON handler. Startup errors return to `main`, which logs once and calls `os.Exit(1)` | Standard library only, structured fields for log search. Same intent as [program initialization](https://google.github.io/styleguide/go/best-practices#program-initialization). |
| Configuration through Google's internal [flags](https://google.github.io/styleguide/go/decisions#flags) | Environment variables read by [config](../../config/README.md) | Container platforms inject environment, not flags |
| Formatting is whatever `gofmt` produces | `gofmt` plus `golangci-lint` with `wsl_v5` and `nlreturn`: one blank line between logical steps | Readability rule of the house standard, enforced by the linter |
| `switch` is a normal tool ([switch and break](https://google.github.io/styleguide/go/decisions#switch-and-break)) | Lookup tables (`map`) instead of `switch` or `if` chains that pick a value or handler by key. `switch` stays for type switches | House preference: new cases become data, not code |

## The rules this base leans on most

| Topic | Rule | Where it shows |
| --- | --- | --- |
| Errors | [Error structure](https://google.github.io/styleguide/go/best-practices#error-structure), [sentinel error placement](https://google.github.io/styleguide/go/best-practices#sentinel-error-placement), [error strings](https://google.github.io/styleguide/go/decisions#error-strings) | [broker/errors.go](../../services/broker/README.md#errorsgo), [item/errors.go](../../services/item/README.md#errorsgo) |
| Interfaces | [Interfaces](https://google.github.io/styleguide/go/decisions#interfaces), [interface ownership](https://google.github.io/styleguide/go/best-practices#interface-ownership-and-visibility) | [broker.go](../../services/broker/README.md#brokergo), [item/repository.go](../../services/item/README.md#repositorygo) |
| Concurrency | [Goroutine lifetimes](https://google.github.io/styleguide/go/decisions#goroutine-lifetimes), [channel direction](https://google.github.io/styleguide/go/best-practices#channel-direction), [contexts](https://google.github.io/styleguide/go/decisions#contexts) | [Worker](../../services/broker/README.md#worker) |
| Global state | [Global state](https://google.github.io/styleguide/go/best-practices#global-state) | [config](../../config/README.md#per-package-configuration), [drivers.go](../../cmd/README.md#driversgo) |
| Tests | [Use package testing](https://google.github.io/styleguide/go/decisions#use-package-testing), [useful test failures](https://google.github.io/styleguide/go/decisions#useful-test-failures), [use real transports](https://google.github.io/styleguide/go/best-practices#use-real-transports) | [tests](../../tests/README.md) |

## Catalog summaries

The catalog keeps short cross-guide summaries in [go/BEST-PRACTICES.md](../../../BEST-PRACTICES.md) and [go/STYLE-DECISIONS.md](../../../STYLE-DECISIONS.md). The two files in this folder are the full, section-by-section index for event workers, and they win where they are more specific.

## Attribution

The Google style guides are © Google and licensed under [CC BY 3.0](https://creativecommons.org/licenses/by/3.0/), as stated in the [google/styleguide](https://github.com/google/styleguide) repository. The files in this folder paraphrase and link to them, and add notes about this base.
