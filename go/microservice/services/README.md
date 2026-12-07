# Serviços

Voltar para a [arquitetura do módulo](../README.md). Consulte também [contratos](../contracts/README.md), [entidades](../domain/entities/README.md), [repositórios](../domain/repositories/README.md), [middleware](../middleware/README.md) e [testes](../tests/README.md).

## Papel da camada

`services/<recurso>` é a fronteira de transporte e de caso de uso do recurso. Ela traduz HTTP para a operação e não incorpora a montagem de conexão SQL. A dependência de dados vem de `lib.UseSqlx`, que entrega o container definido em `domain/repositories`.

## Arquivos e visibilidade

Para a forma predominante da fonte, use `services/<recurso>/<recurso>.routes.go`, `services/<recurso>/<recurso>.controller.go` e `services/<recurso>/<recurso>.service.go`, todos no mesmo pacote `<recurso>`.

- `<recurso>.routes.go` exporta `Routes(router *mux.Router)` e apenas registra método, caminho e manipulador.
- `<recurso>.controller.go` mantém manipuladores HTTP privados com o padrão `handle<Operacao>`. Ele valida parâmetro, query e corpo, chama serviço, escolhe status e produz JSON pelo helper.
- `<recurso>.service.go` contém a operação de aplicação. Exporte-a quando outros pacotes precisarem chamá-la. O controller pode chamar funções privadas do próprio pacote. Operações com banco, rede ou fila aceitam `context.Context`. Elas aplicam um prazo limitado derivado do contexto recebido e preservam a causa dos erros.

A fonte também contém a variação `services/<recurso>/routes.go`, `handlers.go` e `service.go`, usada para um recurso agrupado. Outra variação é `<recurso>.interface.go` ao lado de controlador, rotas e serviço para encapsular uma integração externa. Um webhook também pode guardar seu payload local em `<recurso>.entity.go` quando o tipo for exclusivo daquele fluxo. Preserve uma dessas formas por recurso. Não misture os dois esquemas sem necessidade real.

## Registro e fluxo

O registrador central chama `services/<recurso>.Routes` por meio de `routes.SetupRoutes`. Para uma integração sem SQL, o serviço pode chamar diretamente o adaptador de fila, armazenamento ou rede. O fluxo esperado é rota → controlador → serviço → `lib.UseSqlx` → interface no container → SQL → controlador → helper de resposta.

O controlador não deve emitir SQL. O serviço não deve conhecer `http.ResponseWriter`. O repositório não deve construir status HTTP. Contratos públicos pertencem a `contracts`. Modelos mapeados ao armazenamento pertencem a `domain/entities`.

## Subrotas e middleware de escopo

Quando um recurso exige autorização ou resiliência própria, seu `Routes` pode criar um subroteador com `PathPrefix`. A variação observada aplica, nesta ordem, autenticação JWT, idempotência e resiliência combinada antes de registrar os endpoints do recurso. Essa ordem é específica a recursos protegidos. Rotas públicas, como saúde, não devem herdar essa política sem requisito.

Integrações opcionais de armazenamento, fila, webhook ou flags ficam em pacote de serviço/adaptador dedicado e recebem configuração na borda. Não torne um provedor concreto obrigatório pela estrutura de diretórios.

## Evolução para v2

`Routes(router *mux.Router)` representa a montagem de v1. Para uma mudança incompatível, acrescente `RoutesV2(router *mux.Router)` no mesmo pacote e registre-o no subroteador irmão por `routes.SetupRoutes(v1, v2 *mux.Router)`. Mantenha controladores e serviços consolidados: extraia uma operação interna compartilhada e deixe a diferença de forma pública em manipuladores ou transformadores pequenos.

Não crie `services/v1` ou `services/v2`. Uma rota só existe na versão que a registra. Se a resposta de v2 exigir outra forma, relacione-a ao [contrato irmão](../contracts/README.md), sem duplicar o caso de uso ou o repositório.

## Falhas esperadas

Entrada ausente, formato inválido e violação de regra de limite retornam erro de cliente. Registro ausente é separado de indisponibilidade de armazenamento. Cancelamento ou expiração do contexto deve manter sua causa para o controlador escolher a resposta apropriada. Falhas de integração devem ser registradas com contexto seguro e nunca expor segredo, token ou cadeia de conexão ao cliente.
