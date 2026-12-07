# Go Style Decisions: index

Section-by-section index of [Go Style Decisions](https://google.github.io/styleguide/go/decisions). Each heading links to the original anchor. "Rule" paraphrases the decision, and "Here" says how it applies to this base. Rows marked "Not applicable" cover Google-internal tooling. The [house rules](README.md#house-rules) take precedence.

Back to [go-style](README.md).

## Naming

| Section | Rule | Here |
| --- | --- | --- |
| [Underscores](https://google.github.io/styleguide/go/decisions#underscores) | No underscores in names, except generated code, `Test`/`Benchmark`/`Example` functions and low-level interop. File names are exempt. | File names may use `snake_case`, such as `http_client.go`. |
| [Package names](https://google.github.io/styleguide/go/decisions#package-names) | Short, lowercase, single word. Avoid names that shadow common variables and vague names like `util`, `common`, `helper`, `model`. | `broker`, `amqp`, `item`, `testdatabase`. |
| [Receiver names](https://google.github.io/styleguide/go/decisions#receiver-names) | One or two letters abbreviating the type, consistent across its methods. Never `this` or `self`. | `w *Worker`, `s *Service`, `d *delivery`, `r *PostgresRepository`. |
| [Constant names](https://google.github.io/styleguide/go/decisions#constant-names) | MixedCaps named by role, never ALL_CAPS or a `k` prefix. | `MessageTypeSynced`, `headerAttempt`. |
| [Initialisms](https://google.github.io/styleguide/go/decisions#initialisms) | Keep one case for an initialism: `URL`, `ID`, `DB`, never `Url` or `Id`. | `Config.URL`, `Message.ID`, `messageID`. |
| [Getters](https://google.github.io/styleguide/go/decisions#getters) | No `Get` prefix. Use `Fetch` or `Compute` for slow or fallible work. | `Delivery.Message()`, `Broker.Acked()`. |
| [Variable names](https://google.github.io/styleguide/go/decisions#variable-names) | Length grows with scope size and shrinks with use count. Omit the type from the name. | `delivery`, `attempt`, `pool`, not `deliveryObj`. |
| [Single-letter variable names](https://google.github.io/styleguide/go/decisions#single-letter-variable-names) | Only where the full word is obvious: receivers, `r` for readers, `w` for writers, loop indices. | Short loops and receivers only. |
| [Repetition](https://google.github.io/styleguide/go/decisions#repetition) | Use package, type and context to drop redundant words. | See the three rows below. |
| [Package vs. exported symbol name](https://google.github.io/styleguide/go/decisions#package-vs-exported-symbol-name) | Do not repeat the package in the symbol: `widget.New`, not `widget.NewWidget`. | `item.Service`, `amqp.Subscriber`. |
| [Variable name vs. type](https://google.github.io/styleguide/go/decisions#variable-name-vs-type) | Do not encode the type in the name unless the value exists in two forms, then use `raw`/`parsed` style names. | `body` and `envelope`, not `bodyBytes`. |
| [External context vs. local names](https://google.github.io/styleguide/go/decisions#external-context-vs-local-names) | Omit words the package, type or receiver already supplies. | `Config.Queue`, not `Config.AMQPQueueName`. |

## Commentary

| Section | Rule | Here |
| --- | --- | --- |
| [Comment line length](https://google.github.io/styleguide/go/decisions#comment-line-length) | Wrap long comments around 80 to 100 columns. | Not applicable: no comments in code. |
| [Doc comments](https://google.github.io/styleguide/go/decisions#doc-comments) | Every exported top-level name has a full-sentence doc comment starting with its name. | Overridden by the [house rules](README.md#house-rules). |
| [Comment sentences](https://google.github.io/styleguide/go/decisions#comment-sentences) | Full sentences are capitalized and punctuated. Fragments are not. | Applies to README prose. |
| [Examples](https://google.github.io/styleguide/go/decisions#examples) | Prefer runnable `Example` functions in `_test.go` files. | Optional for `services/broker`. |
| [Named result parameters](https://google.github.io/styleguide/go/decisions#named-result-parameters) | Name results only when they clarify or when a deferred closure must change them. Avoid naked returns except in tiny functions. | `handle(...) (err error)` in the worker, so the deferred `recover` can set it. |
| [Package comments](https://google.github.io/styleguide/go/decisions#package-comments) | One package comment directly above the `package` clause. | Overridden by the [house rules](README.md#house-rules). |

## Imports

| Section | Rule | Here |
| --- | --- | --- |
| [Import renaming](https://google.github.io/styleguide/go/decisions#import-renaming) | Rename only to avoid collisions or for clarity, consistently across files. | `amqp091 "github.com/rabbitmq/amqp091-go"` inside package `amqp`. |
| [Import grouping](https://google.github.io/styleguide/go/decisions#import-grouping) | Standard library first, then other packages, then protobuf, then side-effect imports. | Enforced by `goimports`. |
| [Import "blank" (import _)](https://google.github.io/styleguide/go/decisions#import-blank-import-_) | Side-effect imports only in `main` or tests. `embed` is an accepted exception. | `embed` in `database/migrations.go`. |
| [Import "dot" (import .)](https://google.github.io/styleguide/go/decisions#import-dot-import-) | Never. | Never. |

## Errors

| Section | Rule | Here |
| --- | --- | --- |
| [Returning errors](https://google.github.io/styleguide/go/decisions#returning-errors) | `error` is the last result. Return the `error` interface, not concrete error pointers. | Every constructor and I/O method. |
| [Error strings](https://google.github.io/styleguide/go/decisions#error-strings) | Lowercase, no trailing punctuation. | `errors.New("invalid item")`. |
| [Handle errors](https://google.github.io/styleguide/go/decisions#handle-errors) | Handle, return, or in rare cases stop the program. Discarding with `_` needs a stated reason. | Reasons live in READMEs per the [house rules](README.md#house-rules). |
| [In-band errors](https://google.github.io/styleguide/go/decisions#in-band-errors) | Do not signal failure with `-1`, `""` or `nil`. Return an extra `ok` or `error`. | `FindByID` returns `ErrItemNotFound`, never a zero `Item` alone. |
| [Indent error flow](https://google.github.io/styleguide/go/decisions#indent-error-flow) | Handle the error first and return, keep the normal path unindented, no `else` after a return. | Mandatory everywhere. |

## Language

| Section | Rule | Here |
| --- | --- | --- |
| [Literal formatting](https://google.github.io/styleguide/go/decisions#literal-formatting) | Prefer composite literals over field-by-field assignment. | Configs and messages are built as literals. |
| [Field names](https://google.github.io/styleguide/go/decisions#field-names) | Use field names for struct literals of types from other packages. | `amqp091.Publishing{Body: ...}`. |
| [Matching braces](https://google.github.io/styleguide/go/decisions#matching-braces) | Closing brace aligned with the opening line, trailing comma on multi-line literals. | `gofmt`. |
| [Cuddled braces](https://google.github.io/styleguide/go/decisions#cuddled-braces) | Cuddle nested literal braces only when indentation matches and values are literals. | Rare. |
| [Repeated type names](https://google.github.io/styleguide/go/decisions#repeated-type-names) | Omit repeated type names in nested slice and map literals. | `gofmt -s`. |
| [Zero-value fields](https://google.github.io/styleguide/go/decisions#zero-value-fields) | Omit zero-value fields unless they are the point. | Test tables omit `wantErr` on success cases. |
| [Nil slices](https://google.github.io/styleguide/go/decisions#nil-slices) | Prefer `var s []T`. Check emptiness with `len`. APIs must not distinguish nil from empty. | Repository list methods. |
| [Indentation confusion](https://google.github.io/styleguide/go/decisions#indentation-confusion) | Avoid wrapped lines that align with the indented block below. | Extract a local instead. |
| [Function formatting](https://google.github.io/styleguide/go/decisions#function-formatting) | Keep signatures on one line. Shorten calls with locals or option structs, not by breaking arbitrarily. | `NewWorker` is the only long signature, split one parameter per line. |
| [Conditionals and loops](https://google.github.io/styleguide/go/decisions#conditionals-and-loops) | Do not break `if` conditions across lines. Extract booleans into named locals. No Yoda conditions. | Mandatory. |
| [Copying](https://google.github.io/styleguide/go/decisions#copying) | Do not copy values containing `sync.Mutex` or similar. Use pointer receivers. | `*Subscriber`, `*Publisher`, `*Broker`. |
| [Don't panic](https://google.github.io/styleguide/go/decisions#dont-panic) | Use errors for normal failures. Stop the program only for configuration errors at startup or impossible states. | Startup errors return to `main`. |
| [Must functions](https://google.github.io/styleguide/go/decisions#must-functions) | `MustX` only for package-level initialization and tests. | Not used in handlers. |
| [Goroutine lifetimes](https://google.github.io/styleguide/go/decisions#goroutine-lifetimes) | Make it obvious when each goroutine exits. No fire-and-forget. | `errgroup` in the [worker](../../services/broker/README.md#worker). |
| [Interfaces](https://google.github.io/styleguide/go/decisions#interfaces) | Do not create interfaces before a real need. Keep them small, defined by the consumer, and return concrete types. | `broker` defines the protocol. Domains define `Repository` where they consume it. |
| [Generics](https://google.github.io/styleguide/go/decisions#generics) | Use type parameters only when they remove real duplication. | `broker.JSONRoute[T]` only. |
| [Pass values](https://google.github.io/styleguide/go/decisions#pass-values) | Do not pass pointers to small values just to save copies. | `Item` and `Message` passed by value. |
| [Receiver type](https://google.github.io/styleguide/go/decisions#receiver-type) | Pointer receivers for mutation, uncopyable fields or large types. Be consistent per type. | `RetryPolicy` and `Config` use value receivers. Stateful types use pointers. |
| [switch and break](https://google.github.io/styleguide/go/decisions#switch-and-break) | No redundant `break`. Use labels to leave an enclosing loop. | Lookup tables preferred per the [house rules](README.md#house-rules). |
| [Synchronous functions](https://google.github.io/styleguide/go/decisions#synchronous-functions) | Prefer synchronous APIs and let callers add concurrency. | `Subscribe` blocks, `Run` blocks. |
| [Type aliases](https://google.github.io/styleguide/go/decisions#type-aliases) | Use type definitions. Aliases only for migrations. | No aliases. |
| [Use %q](https://google.github.io/styleguide/go/decisions#use-q) | Use `%q` to quote strings in messages. | `fmt.Errorf("unknown broker driver %q", name)`. |
| [Use any](https://google.github.io/styleguide/go/decisions#use-any) | Write `any`, not `interface{}`. | Mandatory. |

## Common libraries

| Section | Rule | Here |
| --- | --- | --- |
| [Flags](https://google.github.io/styleguide/go/decisions#flags) | Google's flag package, `snake_case` flag names, flags only in `main`. | Environment variables instead, per the [house rules](README.md#house-rules). |
| [Logging](https://google.github.io/styleguide/go/decisions#logging) | Google's `log` package (glog in open source). | `log/slog`, per the [house rules](README.md#house-rules). |
| [Contexts](https://google.github.io/styleguide/go/decisions#contexts) | `context.Context` is the first parameter, never stored in structs. `context.Background()` only at entry points. | `cmd` creates the root context. The worker derives every other one. |
| [Custom contexts](https://google.github.io/styleguide/go/decisions#custom-contexts) | Never define custom context types. | Never. |
| [crypto/rand](https://google.github.io/styleguide/go/decisions#cryptorand) | Use `crypto/rand` for keys and tokens, never `math/rand`. | `math/rand/v2` only for retry jitter, which is not a secret. |

## Useful test failures

| Section | Rule | Here |
| --- | --- | --- |
| [Assertion libraries](https://google.github.io/styleguide/go/decisions#assertion-libraries) | Do not create or use assertion libraries. | No testify. |
| [Identify the function](https://google.github.io/styleguide/go/decisions#identify-the-function) | Failure messages name the function: `Func(input) = got, want want`. | [tests](../../tests/README.md#unit). |
| [Identify the input](https://google.github.io/styleguide/go/decisions#identify-the-input) | Include short inputs, or a descriptive case name for large ones. | Case names in tables. |
| [Got before want](https://google.github.io/styleguide/go/decisions#got-before-want) | Print the actual value before the expected one. Label diff direction. | `(-want +got)` labels. |
| [Full structure comparisons](https://google.github.io/styleguide/go/decisions#full-structure-comparisons) | Compare whole values, not field by field. | `cmp.Diff` on whole entities. |
| [Compare stable results](https://google.github.io/styleguide/go/decisions#compare-stable-results) | Do not compare serialized output byte for byte. Parse and compare semantically. | Envelope tests decode JSON before comparing. |
| [Keep going](https://google.github.io/styleguide/go/decisions#keep-going) | Prefer `t.Error` so one run reports every failure. `t.Fatal` only when continuing is meaningless. | Mandatory. |
| [Equality comparison and diffs](https://google.github.io/styleguide/go/decisions#equality-comparison-and-diffs) | Use `cmp.Equal` and `cmp.Diff`, not `reflect.DeepEqual`. | `github.com/google/go-cmp/cmp`. |
| [Level of detail](https://google.github.io/styleguide/go/decisions#level-of-detail) | Give enough context to diagnose the failure without rerunning. | Include attempt and outcome in worker test failures. |
| [Print diffs](https://google.github.io/styleguide/go/decisions#print-diffs) | Print diffs for large values, on a new line, with direction. | Mandatory for struct comparisons. |
| [Test error semantics](https://google.github.io/styleguide/go/decisions#test-error-semantics) | Check errors with `errors.Is` or presence, never by message text. | Mandatory. |

## Test structure

| Section | Rule | Here |
| --- | --- | --- |
| [Subtests](https://google.github.io/styleguide/go/decisions#subtests) | Use subtests for table cases and isolation. Each must run alone with `-run`. | `t.Run(tt.name, ...)`. |
| [Subtest names](https://google.github.io/styleguide/go/decisions#subtest-names) | Short, readable, usable as filters, no slashes or spaces. | `missing_id`, `stale_update`. |
| [Table-driven tests](https://google.github.io/styleguide/go/decisions#table-driven-tests) | Use tables when cases share logic. Split cases that need different logic. | Message and settle tests. |
| [Data-driven test cases](https://google.github.io/styleguide/go/decisions#data-driven-test-cases) | Avoid branching setup on table fields. Write separate tests instead. | Separate unit and integration tests. |
| [Identifying the row](https://google.github.io/styleguide/go/decisions#identifying-the-row) | Identify failing rows by name and input, not index. | Case names. |
| [Test helpers](https://google.github.io/styleguide/go/decisions#test-helpers) | Helpers do setup and cleanup and call `t.Helper()`. | [testdatabase](../../tests/testdatabase/README.md). |
| [Test package](https://google.github.io/styleguide/go/decisions#test-package) | Choose between same-package and `_test` package tests. | External `_test` packages under `tests/`. |
| [Tests in the same package](https://google.github.io/styleguide/go/decisions#tests-in-the-same-package) | Same package name to reach unexported identifiers. | Only for unexported behavior unreachable through the API, per [tests](../../tests/README.md#layout). |
| [Tests in a different package](https://google.github.io/styleguide/go/decisions#tests-in-a-different-package) | `_test` suffix for integration tests or to break cycles. | Every test package. |
| [Use package testing](https://google.github.io/styleguide/go/decisions#use-package-testing) | Standard `testing` is the only framework. | Plus `go-cmp` for comparisons. |

## Non-decisions

[Non-decisions](https://google.github.io/styleguide/go/decisions#non-decisions) lists questions Google leaves open: `var i int` vs `i := 0`, `&T{}` vs `new(T)`, and argument order in `cmp.Diff`. This base picks `var x T` for zero values used later, `&T{...}` for constructors, and `cmp.Diff(want, got)` everywhere.
