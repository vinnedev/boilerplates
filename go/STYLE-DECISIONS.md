# Go style decisions

Google's Go Style Decisions supplement its core guide with conventions for readability. Apply these decisions when writing or reviewing a service. [Google Go Style Decisions](https://google.github.io/styleguide/go/decisions)

| Decision | Application | Source |
| --- | --- | --- |
| Identifiers | Preserve initialisms in names such as `userID` and `HTTPClient`. Use a consistent short receiver name across a type's methods. | [Initialisms](https://google.github.io/styleguide/go/decisions#initialisms) · [Receiver names](https://google.github.io/styleguide/go/decisions#receiver-names) |
| Error flow | Handle an error and return early so the successful operation follows at the outer indentation level. | [Indent error flow](https://google.github.io/styleguide/go/decisions#indent-error-flow) |
| Context | Take `r.Context()` from the handler. Pass `ctx` first in downstream calls so cancellation and deadlines reach the database or external client. | [Contexts](https://google.github.io/styleguide/go/decisions#contexts) |
| Concurrency | When starting a goroutine, make its exit condition clear and identify who waits for it to finish. | [Goroutine lifetimes](https://google.github.io/styleguide/go/decisions#goroutine-lifetimes) |
| Tests | Group cases with the same logic in tables. On failure, show the input, the actual result, and the expected result. Test the meaning of an error through observable behavior. | [Table-driven tests](https://google.github.io/styleguide/go/decisions#table-driven-tests) · [Got before want](https://google.github.io/styleguide/go/decisions#got-before-want) · [Error semantics](https://google.github.io/styleguide/go/decisions#test-error-semantics) |

Other decisions cover [import grouping](https://google.github.io/styleguide/go/decisions#import-grouping), [literal formatting](https://google.github.io/styleguide/go/decisions#literal-formatting), [nil slices](https://google.github.io/styleguide/go/decisions#nil-slices), and [generics](https://google.github.io/styleguide/go/decisions#generics).

## Local package naming convention

Google recommends short lowercase package names, generally without underscores. When reproducing the reference architecture, keep its compound package names and its `_rep` suffix for repository packages. [Local repository convention](http/domain/repositories/README.md) · [Google's package naming decision](https://google.github.io/styleguide/go/decisions#package-names)

[Best practices](BEST-PRACTICES.md) · [HTTP architecture map](http/README.md) · [Implementation and review prompts](http/PROMPTS.md)
