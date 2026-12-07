# Construir um microsserviço do zero

Use este roteiro no diretório onde o novo serviço vai viver. Para preparar o pedido, abra os [prompts](PROMPTS.md). Para decidir onde um arquivo pertence, consulte o [mapa de pastas](README.md).

| Passo | O que construir no destino | Como conferir |
| --- | --- | --- |
| 1. Definir o contrato | Registre caminho do módulo, nome do serviço, recursos, versão, método, caminho, campos de entrada/saída, erros esperados e dependências externas. Identifique quais rotas são públicas ou protegidas. | É possível escrever uma chamada com entrada e resposta esperada para cada operação. |
| 2. Preparar a raiz | Inicialize `go.mod`, registre as dependências usadas em `go.sum`, documente como rodar e componha a configuração de exemplo do serviço. | Uma configuração local fresca tem valores ou instruções suficientes para iniciar. [Configuração](config/README.md) |
| 3. Montar o servidor | Em `cmd/main.go`, prepare o router, políticas globais, grupo da v1, timeouts e encerramento. Passe o subrouter de versão para `routes.SetupRoutes`. | A raiz de versão responde, o servidor encerra por sinal e os caminhos desconhecidos recebem 404. [Entrada](cmd/README.md) · [Rotas](routes/README.md) |
| 4. Definir os tipos | Modele o contrato público da operação e, se houver persistência, a entidade com as colunas e sua nulabilidade. | Uma mudança no JSON de uma versão pode ser feita preservando a entidade usada para SQL. [Contratos](contracts/README.md) · [Entidades](domain/entities/README.md) |
| 5. Conectar a persistência necessária | Declare a interface por recurso, implemente o repositório, registre-o no container e configure o pool compartilhado. | A operação recebe contexto, a leitura usa o leitor e a gravação usa o escritor. [Repositórios](domain/repositories/README.md) · [Clientes](lib/README.md) |
| 6. Implementar uma operação inteira | No pacote do recurso, crie serviço, controller e arquivo de rotas. Registre esse recurso no grupo escolhido. | A chamada real percorre a rota, o controller, o serviço e a dependência e retorna o contrato combinado. [Serviços](services/README.md) · [Helpers](helpers/README.md) |
| 7. Aplicar políticas e evoluir versões | Aplique logs globais e, quando o recurso exigir, autenticação e autorização ao grupo correspondente. Quando houver contrato v2, monte um grupo irmão da v1 e registre explicitamente as operações da nova versão. | A v1 continua respondendo ao cliente antigo. Mudanças de representação usam a lógica de negócio compartilhada. [Middleware](middleware/README.md) · [Rotas](routes/README.md) |
| 8. Validar e documentar | Escreva os testes de helpers, serviços e contratos. Documente configuração, rotas e execução local. Se houver contêiner ou CI, configure-os na raiz do serviço de destino. | A partir de um checkout novo, os passos documentados passam. Registre o resultado de formatação, vet, testes e build. [Testes](tests/README.md) · [Documentação](docs/README.md) · [CI](.github/workflows/README.md) |

## Exemplo para seguir de ponta a ponta

Imagine um catálogo com consulta por ID. Troque o recurso e os campos pelo domínio solicitado.

1. O contrato de `GET /api/v1/products/7` devolve o registro com `id` e `name`. A v2 vai expor os mesmos dados dentro de `data`. O ID inválido resulta em 400 e o válido ausente em 404.
2. A representação pública vive em `contracts/product.go`. A entidade que descreve a linha fica em `domain/entities/products.entity.go`. A leitura por ID aparece na interface e na implementação em `domain/repositories/products/`, acessadas pelo campo `Products` do container.
3. No pacote `services/products/`, o controller converte o parâmetro de rota e chama a consulta do serviço. O serviço usa o contexto e o repositório. A versão muda a apresentação do resultado. A consulta e o pool permanecem compartilhados.
4. `cmd/main.go` monta os dois subrouters. `routes/routes.go` distribui os registros. `products.routes.go` declara o método e o caminho relativo `/products/{id}`.
5. Os testes em `tests/services/products/` chamam a mesma rota pelas duas versões e conferem o JSON de cada uma. Teste também um método incorreto e um caminho registrado apenas na v1. Isso detecta um registro que foi parar no grupo errado.

## Critérios de conclusão no serviço de destino

Na revisão, consulte as [boas práticas](../BOAS-PRATICAS.md) para erros, interfaces e aceitação, e as [decisões de estilo](../DECISOES-DE-ESTILO.md) para nomes, contexto e diagnóstico de testes.

- A árvore construída corresponde aos guias das camadas usadas. Os três arquivos do recurso estão no mesmo pacote.
- O prefixo de versão é definido uma vez no bootstrap. Cada recurso registra caminhos relativos no grupo recebido.
- Dependências externas, autorização e contratos refletem os requisitos do serviço. Valores sensíveis entram pelo ambiente.
- O contrato existente continua coberto após introduzir uma v2. O teste percorre o router e verifica status e corpo.
- O relatório final identifica os caminhos criados, os testes executados e qualquer comportamento que dependa de um ambiente ainda indisponível.
