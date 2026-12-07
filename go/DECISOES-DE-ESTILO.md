# Go · Decisões de estilo

Síntese das decisões de legibilidade que o Google adota para Go, subordinadas ao guia principal da organização. Use-as na escrita e na revisão do novo serviço. [Google · Go Style Decisions](https://google.github.io/styleguide/go/decisions)

| Decisão | Como aplicar | Seção original |
| --- | --- | --- |
| Identificadores | Preserve siglas em nomes como `userID` e `HTTPClient`. Use o mesmo nome curto de receiver nos métodos de um tipo. | [Siglas](https://google.github.io/styleguide/go/decisions#initialisms) · [Receivers](https://google.github.io/styleguide/go/decisions#receiver-names) |
| Fluxo de erro | Trate a falha e retorne cedo. Deixe a operação bem-sucedida seguir no nível principal de indentação. | [Fluxo de erro](https://google.github.io/styleguide/go/decisions#indent-error-flow) |
| Contexto | O handler obtém `r.Context()`. Nas chamadas seguintes, passe `ctx` primeiro para que cancelamento e prazo alcancem o banco ou cliente externo. | [Contexts](https://google.github.io/styleguide/go/decisions#contexts) |
| Concorrência | Ao iniciar uma goroutine, deixe evidente quando ela termina e quem aguarda sua conclusão. | [Ciclo de vida](https://google.github.io/styleguide/go/decisions#goroutine-lifetimes) |
| Testes | Agrupe casos com lógica igual em tabelas. Na falha, indique entrada, resultado obtido e esperado. Verifique a categoria do erro pelo comportamento observável. | [Tabelas](https://google.github.io/styleguide/go/decisions#table-driven-tests) · [Diagnóstico](https://google.github.io/styleguide/go/decisions#got-before-want) · [Semântica de erros](https://google.github.io/styleguide/go/decisions#test-error-semantics) |

Para casos específicos, veja também [agrupamento de imports](https://google.github.io/styleguide/go/decisions#import-grouping), [literais](https://google.github.io/styleguide/go/decisions#literal-formatting), [slices nil](https://google.github.io/styleguide/go/decisions#nil-slices) e [uso de genéricos](https://google.github.io/styleguide/go/decisions#generics).

## Convenção local de pacotes

O Google recomenda nomes de pacote curtos em minúsculas e, em geral, sem sublinhados. Neste catálogo, preserve os nomes compostos e o sufixo `_rep` ao reproduzir a arquitetura de referência. Essa escolha está documentada no [guia local de repositórios](microservice/domain/repositories/README.md). [Decisão original sobre pacotes](https://google.github.io/styleguide/go/decisions#package-names)

[Boas práticas](BOAS-PRATICAS.md) · [Mapa do microsserviço](microservice/README.md) · [Prompts de implementação e revisão](microservice/PROMPTS.md)
