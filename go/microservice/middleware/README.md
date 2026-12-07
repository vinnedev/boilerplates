# middleware/ — política de requisição

Um middleware simples segue a assinatura `func(http.Handler) http.Handler`. Quando exige configuração, uma função de composição recebe a política e devolve o middleware. Registre componentes globais no [bootstrap](../cmd/README.md) e componentes específicos no subrouter do [recurso](../services/README.md).

| Arquivo no destino | Quando criar e como aplicar |
| --- | --- |
| `logging.go` | A referência aplica `LoggingMiddleware` ao router. Reutilize ou gere `X-Request-ID`, derive a correlação quando ausente e registre método, caminho, status, duração e tamanho da resposta com o [logger compartilhado](../lib/README.md). |
| `auth.go` | Quando o recurso for protegido, valide a identidade, coloque os dados autorizados no contexto e aplique a permissão exigida. As regras de quem pode chamar a operação pertencem ao domínio de destino. |
| `idempotency.go` | Para operações que podem ser repetidas, defina escopo da chave, prazo de retenção e armazenamento adequado ao número de instâncias. |
| `resilience.go` | Quando uma dependência exigir tratamento de falha transitória, concentre a política de retentativa e circuit breaker e respeite o prazo da requisição. |

No grupo protegido da referência, a ordem é autenticação → idempotência → resiliência → handler. Isso permite que a decisão sobre uma requisição repetida use o escopo da identidade já validada. Para operações com efeitos externos, repita apenas o trabalho cujo contrato permita repetição.

**Conferência.** Teste o comportamento de uma chamada autorizada e de outra rejeitada, e a possibilidade de relacionar a requisição ao log pela correlação. Documente no novo serviço os cabeçalhos efetivamente aceitos e devolvidos.

[Montagem por versão](../routes/README.md) · [Documentação de logs](../docs/README.md) · [Mapa](../README.md)
