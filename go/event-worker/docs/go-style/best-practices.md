# Go Style Best Practices: index

Section-by-section index of [Go Style Best Practices](https://google.github.io/styleguide/go/best-practices). Each heading links to the original anchor. "Guidance" paraphrases the section, and "Here" says how it applies to this base. The original is advisory and often lists tradeoffs, so read it before departing from the choice recorded here. The [house rules](README.md#house-rules) take precedence.

Back to [go-style](README.md).

## Naming

| Section | Guidance | Here |
| --- | --- | --- |
| [Function and method names](https://google.github.io/styleguide/go/best-practices#function-and-method-names) | Names read well at the call site. | `items.Sync`, `worker.Run`, `router.Handle`. |
| [Avoid repetition](https://google.github.io/styleguide/go/best-practices#avoid-repetition) | Leave out the package name, receiver type, parameter names and result types when the call site already shows them. | `amqp.NewSubscriber`, not `amqp.NewAMQPSubscriber`. |
| [Naming conventions](https://google.github.io/styleguide/go/best-practices#naming-conventions) | Functions that return a value get noun-like names, functions that act get verb-like names, and type variants get a suffix. | `Delay`, `Exhausted`, `Upsert`, `FindByID`. |
| [Test double and helper packages](https://google.github.io/styleguide/go/best-practices#test-double-and-helper-packages) | Test helper packages append `test` to the production package name. Name doubles by behavior. | `testdatabase`, `testbroker`. Fakes stay unexported in test files. |
| [Creating test helper packages](https://google.github.io/styleguide/go/best-practices#creating-test-helper-packages) | Put shared doubles in a dedicated test package. | `tests/testbroker`. |
| [Simple case](https://google.github.io/styleguide/go/best-practices#simple-case) | A single double can be called `Stub`. | Not needed. |
| [Multiple test double behaviors](https://google.github.io/styleguide/go/best-practices#multiple-test-double-behaviors) | Name doubles after the behavior they simulate, such as `AlwaysCharges`. | `failingRepository`, `staleRepository`. |
| [Multiple doubles for multiple types](https://google.github.io/styleguide/go/best-practices#multiple-doubles-for-multiple-types) | Use explicit type-based names when several types need doubles. | Not needed. |
| [Local variables in tests](https://google.github.io/styleguide/go/best-practices#local-variables-in-tests) | Prefix double variables so they stand out from real values. | `fakeRepository`. |
| [Shadowing](https://google.github.io/styleguide/go/best-practices#shadowing) | Reusing a variable with `:=` is fine when the old value is no longer needed. Shadowing with `:=` in an inner scope causes bugs. Do not shadow package names like `url`. | Enforced by `govet` shadow checks in lint. |
| [Util packages](https://google.github.io/styleguide/go/best-practices#util-packages) | No `util`, `helper` or `common` packages. Names should read well at the call site. | Mandatory. |

## Package size

| Section | Guidance | Here |
| --- | --- | --- |
| [Package size](https://google.github.io/styleguide/go/best-practices#package-size) | Keep tightly coupled types together and split conceptually distinct areas. Avoid both huge files and many tiny files. There is no one-type-per-file rule. | One package per domain with five files. One package per transport. |

## Imports

| Section | Guidance | Here |
| --- | --- | --- |
| [Protocol Buffer Messages and Stubs](https://google.github.io/styleguide/go/best-practices#protocol-buffer-messages-and-stubs) | Import protobuf packages with a `pb` suffix and gRPC stubs with a `grpc` suffix. | Applies only if a payload uses protobuf. |
| [Import ordering](https://google.github.io/styleguide/go/best-practices#import-ordering) | Points to the decisions page. | See [import grouping](decisions.md#imports). |

## Error handling

| Section | Guidance | Here |
| --- | --- | --- |
| [Error handling](https://google.github.io/styleguide/go/best-practices#error-handling) | Handle errors deliberately and decide where in the call stack they are best handled. `errgroup` fits groups where only the first error matters. | The worker is the only place that decides what a failure means. |
| [Error structure](https://google.github.io/styleguide/go/best-practices#error-structure) | Give errors structure, such as sentinels or types, so callers use `errors.Is` and `errors.As` instead of string matching. | `broker.ErrPermanent`, `item.ErrInvalidItem`. String matching from `sync-service` is an [anti-pattern](../anti-patterns.md). |
| [Adding information to errors](https://google.github.io/styleguide/go/best-practices#adding-information-to-errors) | Add context the underlying error lacks. Avoid redundancy and phrases like "failed to". Use `%w` only when callers should inspect the cause. | `fmt.Errorf("upsert item %s: %w", id, err)`. |
| [Placement of %w in errors](https://google.github.io/styleguide/go/best-practices#placement-of-w-in-errors) | Put `%w` at the end so the message reads from outermost to innermost. | Default form. |
| [Sentinel error placement](https://google.github.io/styleguide/go/best-practices#sentinel-error-placement) | When wrapping a sentinel, put it at the start so the category reads first. | `fmt.Errorf("%w: %w", ErrMalformedEnvelope, err)`. |
| [Logging errors](https://google.github.io/styleguide/go/best-practices#logging-errors) | Log messages say what went wrong with diagnostic detail. If you return an error, usually do not log it too. | Handlers return, the worker logs once. |
| [Custom verbosity levels](https://google.github.io/styleguide/go/best-practices#custom-verbosity-levels) | Use verbose levels for tracing and avoid expensive work when they are off. | `slog` levels via `LOG_LEVEL`. Use `logger.Enabled` before expensive debug output. |
| [Program initialization](https://google.github.io/styleguide/go/best-practices#program-initialization) | Propagate initialization errors up to `main`, which exits with an actionable message instead of a stack trace. | `run() error` in [cmd](../../cmd/README.md#composition-order). |
| [Program checks and panics](https://google.github.io/styleguide/go/best-practices#program-checks-and-panics) | Prefer returning errors. Terminate only when an invariant violation leaves state unrecoverable. | No panics in service code. |
| [When to panic](https://google.github.io/styleguide/go/best-practices#when-to-panic) | Panic for API misuse or as an internal detail always recovered at the package boundary. | The worker recovers handler panics and treats them as transient failures. |

## Documentation

| Section | Guidance | Here |
| --- | --- | --- |
| [Documentation](https://google.github.io/styleguide/go/best-practices#documentation) | Document what is not obvious from the signature. | In READMEs, per the [house rules](README.md#house-rules). |
| [Conventions](https://google.github.io/styleguide/go/best-practices#conventions) | Focus documentation on behavior that callers need. | Folder README tables. |
| [Parameters and configuration](https://google.github.io/styleguide/go/best-practices#parameters-and-configuration) | Document non-obvious parameters and fields only. | Variable tables in [config](../../config/README.md#variables) and driver READMEs. |
| [Contexts](https://google.github.io/styleguide/go/best-practices#contexts) | Cancellation is implied. Document only context behavior that differs, such as returning an error other than `ctx.Err()`. | `Subscribe` returns `nil` on cancellation, documented in [broker](../../services/broker/README.md#subscriber). |
| [Concurrency](https://google.github.io/styleguide/go/best-practices#concurrency) | Read-only operations are assumed safe. Document mutating operations and synchronization. | Driver READMEs state which types are safe for concurrent use. |
| [Cleanup](https://google.github.io/styleguide/go/best-practices#cleanup) | Document what the caller must release. | Subscriber and Publisher `Close()`, pool `Close()`, in [cmd](../../cmd/README.md#shutdown). |
| [Errors](https://google.github.io/styleguide/go/best-practices#errors) | Document the sentinels and error types a function returns. | Error tables in domain READMEs. |
| [Preview](https://google.github.io/styleguide/go/best-practices#preview) | Preview generated documentation. | Not applicable. |
| [Godoc formatting](https://google.github.io/styleguide/go/best-practices#godoc-formatting) | Paragraphs, examples, verbatim blocks and headings in doc comments. | Not applicable. |
| [Signal boosting](https://google.github.io/styleguide/go/best-practices#signal-boosting) | Make unusual-looking code stand out, such as an `err == nil` check. | Without comments: extract a named boolean or helper so the unusual condition is named. |

## Variable declarations

| Section | Guidance | Here |
| --- | --- | --- |
| [Initialization](https://google.github.io/styleguide/go/best-practices#initialization) | Prefer `:=` over `var` for non-zero initial values. | Mandatory. |
| [Declaring variables with zero values](https://google.github.io/styleguide/go/best-practices#declaring-variables-with-zero-values) | Use `var x T` for empty values that are ready for later use, such as unmarshal targets. | `var envelope Envelope` before `json.Unmarshal`. |
| [Composite literals](https://google.github.io/styleguide/go/best-practices#composite-literals) | Use composite literals when initial members are known. | Configs, messages and route maps. |
| [Size hints](https://google.github.io/styleguide/go/best-practices#size-hints) | Preallocate only when measurements justify it. | `make(map[string]string, len(raw.Headers))` where the size is known exactly. |
| [Channel direction](https://google.github.io/styleguide/go/best-practices#channel-direction) | Declare send-only or receive-only channel parameters. | `Subscribe(ctx, deliveries chan<- Delivery)`. |

## Function argument lists

| Section | Guidance | Here |
| --- | --- | --- |
| [Function argument lists](https://google.github.io/styleguide/go/best-practices#function-argument-lists) | Keep signatures readable as argument counts grow. | Constructors take a config struct. |
| [Option structure](https://google.github.io/styleguide/go/best-practices#option-structure) | Collect many arguments into a final struct parameter. Contexts never go inside it. | `WorkerConfig`, driver `Config`. |
| [Variadic options](https://google.github.io/styleguide/go/best-practices#variadic-options) | Functional options for rarely changed or extensible settings. | `classifiers ...Classifier` in `NewWorker` is the only variadic. |

## Complex command-line interfaces

| Section | Guidance | Here |
| --- | --- | --- |
| [Complex command-line interfaces](https://google.github.io/styleguide/go/best-practices#complex-command-line-interfaces) | For subcommands, prefer `subcommands`, or `cobra` when more features are needed. Keep CLI code apart from library code. | Not applicable: the worker has no CLI. |

## Tests

| Section | Guidance | Here |
| --- | --- | --- |
| [Tests](https://google.github.io/styleguide/go/best-practices#tests) | Keep failures in `Test` functions and helpers focused on setup. | [tests](../../tests/README.md). |
| [Leave testing to the Test function](https://google.github.io/styleguide/go/best-practices#leave-testing-to-the-test-function) | Test helpers do setup and cleanup. Validation helpers return errors instead of failing the test themselves. | `testdatabase.Start` fails on environment errors only. |
| [Designing extensible validation APIs](https://google.github.io/styleguide/go/best-practices#designing-extensible-validation-apis) | When others must test against your contract, ship a validation suite. | [testbroker.RunContract](../../tests/testbroker/README.md). |
| [Acceptance testing](https://google.github.io/styleguide/go/best-practices#acceptance-testing) | An acceptance test checks an implementation against an interface contract, reporting all violations. | Every driver runs the contract suite. |
| [Writing an acceptance test](https://google.github.io/styleguide/go/best-practices#writing-an-acceptance-test) | Worked example of building such a suite. | Model for `testbroker`. |
| [Use real transports](https://google.github.io/styleguide/go/best-practices#use-real-transports) | Test integrations with the real client against a test backend instead of hand-written client mocks. | Real brokers and PostgreSQL in containers. The memory driver honors the full contract. |
| [t.Error vs. t.Fatal](https://google.github.io/styleguide/go/best-practices#terror-vs-tfatal) | `t.Fatal` for setup failures. In tables, `t.Fatal` inside `t.Run` or `t.Error` with `continue`. | Mandatory. |
| [Error handling in test helpers](https://google.github.io/styleguide/go/best-practices#error-handling-in-test-helpers) | Helpers may call `t.Fatalf` with context and must call `t.Helper()`. | [testdatabase](../../tests/testdatabase/README.md). |
| [Don't call t.Fatal from separate goroutines](https://google.github.io/styleguide/go/best-practices#dont-call-tfatal-from-separate-goroutines) | Only the test goroutine may call `t.Fatal`. Others use `t.Error` and return. | Worker tests run `Run` in a goroutine and report through a channel. |
| [Use field names in struct literals](https://google.github.io/styleguide/go/best-practices#use-field-names-in-struct-literals) | Name fields in table cases, especially long tables or adjacent fields of the same type. | Mandatory. |
| [Keep setup code scoped to specific tests](https://google.github.io/styleguide/go/best-practices#keep-setup-code-scoped-to-specific-tests) | Call setup explicitly in the tests that need it, not globally. | Each integration test calls `testdatabase.Start`. |
| [When to use a custom TestMain entrypoint](https://google.github.io/styleguide/go/best-practices#when-to-use-a-custom-testmain-entrypoint) | `TestMain` only for package-wide setup that needs teardown. | Shared broker container per driver package. |
| [Amortizing common test setup](https://google.github.io/styleguide/go/best-practices#amortizing-common-test-setup) | `sync.Once` for expensive setup that needs no teardown. | Rarely needed. |

## String concatenation

| Section | Guidance | Here |
| --- | --- | --- |
| [Prefer "+" for simple cases](https://google.github.io/styleguide/go/best-practices#prefer--for-simple-cases) | Use `+` for a few strings. | `cfg.Queue + ".retry"`. |
| [Prefer fmt.Sprintf when formatting](https://google.github.io/styleguide/go/best-practices#prefer-fmtsprintf-when-formatting) | Use `fmt.Sprintf` for formatted strings, and `fmt.Fprintf` when writing to an `io.Writer`. | Error and ID formatting. |
| [Prefer strings.Builder for constructing a string piecemeal](https://google.github.io/styleguide/go/best-practices#prefer-stringsbuilder-for-constructing-a-string-piecemeal) | Repeated `+` or `Sprintf` in a loop is quadratic. Use `strings.Builder`. | Mandatory in loops. |
| [Constant strings](https://google.github.io/styleguide/go/best-practices#constant-strings) | Use raw string literals for multi-line constants. | SQL constants in repositories. |

## Global state

| Section | Guidance | Here |
| --- | --- | --- |
| [Global state](https://google.github.io/styleguide/go/best-practices#global-state) | Libraries should not force clients to use package-level state. Pass dependencies explicitly. | Every dependency goes through a constructor. |
| [Major forms of package state APIs](https://google.github.io/styleguide/go/best-practices#major-forms-of-package-state-apis) | Problem forms: top-level mutable variables, service locators, callback registries and singleton clients. | `sync-service` read configuration into package variables at init: an [anti-pattern](../anti-patterns.md). |
| [Litmus tests](https://google.github.io/styleguide/go/best-practices#litmus-tests) | Global state is unsafe when independent code or tests interact through it, when tests want to replace it, or when init order matters. | The driver registry and lookup tables are immutable after startup, so they pass. |
| [Providing a default instance](https://google.github.io/styleguide/go/best-practices#providing-a-default-instance) | A convenience package-level API must be a thin proxy over instance APIs and used only by binaries. | Not used. |

## Interfaces

| Section | Guidance | Here |
| --- | --- | --- |
| [Interfaces](https://google.github.io/styleguide/go/best-practices#interfaces) | Interfaces are structural tools. Do not over-engineer with them. | Three small interfaces in `broker`, one per domain repository. |
| [Avoid unnecessary interfaces](https://google.github.io/styleguide/go/best-practices#avoid-unnecessary-interfaces) | Do not create an interface just because a type is called a service or repository. Create one for multiple implementations, decoupling or hiding a large API. | `Repository` exists because the service has a real PostgreSQL implementation and a fake. Services themselves have no interface. |
| [Interface ownership and visibility](https://google.github.io/styleguide/go/best-practices#interface-ownership-and-visibility) | The consumer usually defines the interface. The producer defines it when the interface is the product, a protocol many implementations follow. | `broker` owns `Delivery`, `Subscriber` and `Publisher` because drivers implement that protocol. |
| [Designing effective interfaces](https://google.github.io/styleguide/go/best-practices#designing-effective-interfaces) | Keep interfaces small and document their contract, edge cases and errors. | Contracts are documented in [broker](../../services/broker/README.md#brokergo) per the [house rules](README.md#house-rules). |
