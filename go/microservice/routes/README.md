# routes/ — quais recursos existem em cada versão

Em `routes/routes.go`, o pacote `routes` recebe os subrouters de [cmd/main.go](../cmd/README.md) e delega o registro aos [pacotes dos recursos](../services/README.md). A assinatura de referência com uma versão é `SetupRoutes(r *mux.Router)`. Cada chamada `recurso.Routes(r)` acrescenta as rotas daquele pacote ao grupo recebido.

## Acrescentar v2

Amplie a assinatura para `SetupRoutes(v1, v2 *mux.Router)` e atualize a chamada no bootstrap. A tabela abaixo mostra o registro para cada decisão de contrato.

| Decisão | Registro no agregador | Onde implementar a diferença |
| --- | --- | --- |
| Uma operação pertence apenas à v1 | `recurso.Routes(v1)` | O registrador declara o método e o caminho relativos. |
| Todas as rotas do registrador têm o mesmo contrato nas duas versões | Chame `recurso.Routes(v1)` e `recurso.Routes(v2)`. | O mesmo handler pode atender os dois grupos. |
| A v2 seleciona outras operações ou muda a resposta | Preserve `recurso.Routes(v1)` e chame `recurso.RoutesV2(v2)`. | O registrador v2 escolhe seus handlers e [contratos](../contracts/README.md). A lógica e o repositório podem ser compartilhados. |

O arquivo `<recurso>.routes.go` declara, por exemplo, `GET /products/{id}`. O prefixo completo só aparece em `cmd/main.go`. Para agrupar operações dentro de um recurso, o registrador pode criar outro subrouter relativo e aplicar nele as [políticas do grupo](../middleware/README.md).

**Conferência.** As URLs `/api/v1/products/7` e `/api/v2/products/7` chegam aos contratos registrados. Uma operação exclusiva da v1 resulta em 404 sob a v2. Uma versão desconhecida resulta em 404 e um método incorreto em uma rota conhecida resulta em 405. Veja a [matriz de testes](../tests/services/README.md).

[Mapa da arquitetura](../README.md)
