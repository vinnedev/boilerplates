# Go best practices

Google's supplementary guide discusses how to apply Go style in context. The following recommendations apply to the services described in this catalog. [Google Go Style Best Practices](https://google.github.io/styleguide/go/best-practices)

| Topic | Application | Source |
| --- | --- | --- |
| Naming | Read a call together with its package and receiver. Shorten the operation name when they already identify the resource. | [Function and method names](https://google.github.io/styleguide/go/best-practices#function-and-method-names) |
| Errors | When wrapping an error, name the operation that gives it meaning. Usually the layer that decides how to handle the failure should log it. | [Adding information](https://google.github.io/styleguide/go/best-practices#adding-information-to-errors) · [Logging errors](https://google.github.io/styleguide/go/best-practices#logging-errors) |
| Startup | Return configuration errors to the entry point, where the service can explain what the operator needs to fix. | [Program initialization](https://google.github.io/styleguide/go/best-practices#program-initialization) |
| Dependencies | Use named fields when arguments are easy to swap. In the repository container, name the reader and writer explicitly. | [Option structure](https://google.github.io/styleguide/go/best-practices#option-structure) |
| Interfaces | Describe the behavior a caller needs. Add another operation when there is a caller for it. | [Designing effective interfaces](https://google.github.io/styleguide/go/best-practices#designing-effective-interfaces) |
| Acceptance tests | Exercise the real transport when the contract depends on it. An HTTP call checks the version prefix, status, and JSON together. | [Acceptance testing](https://google.github.io/styleguide/go/best-practices#acceptance-testing) · [Real transports](https://google.github.io/styleguide/go/best-practices#use-real-transports) |

The source also covers [global state](https://google.github.io/styleguide/go/best-practices#global-state), [variable declarations](https://google.github.io/styleguide/go/best-practices#variable-declarations), [imports](https://google.github.io/styleguide/go/best-practices#imports), and [documentation](https://google.github.io/styleguide/go/best-practices#documentation).

For examples of where these decisions belong, see [repository composition](http/domain/repositories/README.md), [services](http/services/README.md), and [HTTP tests](http/tests/services/README.md). For language conventions, see [style decisions](STYLE-DECISIONS.md).
