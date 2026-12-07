# Como uma requisição percorre o serviço

Para entender os limites dos pacotes, siga `GET /api/v1/items/1`. O mesmo registro também é exposto na v2, com outra representação.

| Etapa | Onde ler | Decisão que pertence a esse ponto |
| --- | --- | --- |
| Inicialização HTTP | `cmd/main.go` | Configurar servidor, CORS, logs, ciclo de vida e subrouters `/api/v1` e `/api/v2`. |
| Composição | `routes/routes.go` | Selecionar os recursos de cada grupo em `SetupRoutes`. |
| Rota do recurso | `services/items/items.routes.go` | Associar `GET /items/{id}` ao handler da versão. |
| Controller | `services/items/items.controller.go` | Ler o parâmetro, tratar ID inválido, traduzir o resultado para o contrato e o status HTTP. |
| Serviço | `services/items/items.service.go` | Receber o contexto, limitar a duração da operação, obter o repositório e executar a consulta do caso de uso. |
| Composição SQL | `lib/sqlx.go` e `domain/repositories/repositories.go` | Compartilhar o pool e construir o `Container` com as interfaces dos repositórios. |
| Persistência | `domain/repositories/items/` | Declarar a interface, implementar a leitura com sqlx, passar o ID como parâmetro e mapear as colunas para a entidade. |
| Resposta | `domain/entities/` e `contracts/` | Manter o modelo de linha estável e projetá-lo na representação pública solicitada. |
| Verificação | `tests/services/items/` | Usar os mesmos grupos de rota para conferir parâmetros, respostas e acesso ao MySQL. |

## Convenções que se repetem

O pacote do recurso reúne os arquivos `<recurso>.routes.go`, `<recurso>.controller.go` e `<recurso>.service.go`. O registrador exportado recebe `*mux.Router`. Handlers HTTP ficam privados ao pacote. Operações usadas por outros pacotes recebem nomes Go exportados. A rota de health é um segundo exemplo, com um serviço pequeno que consulta o repositório `Ping`.

O pacote de repositório usa o sufixo `_rep`. O construtor `NewSqlxRepository(writer, reader)` devolve a interface. A implementação `repoSqlx` guarda os dois handles. `repositories.Options` permite fornecer o mesmo pool para ambos, como neste exemplo, ou atribuir um leitor dedicado. A entidade descreve os campos lidos do banco. Ao ampliar o recurso, selecione colunas explícitas e passe filtros como argumentos.

Há duas variações de nomenclatura na referência. Um pacote com vários handlers de escopo usa `handlers.go`, `routes.go` e `service.go`. Um adaptador usado apenas como cliente de infraestrutura cabe em um arquivo `<provedor>.go`. Para criar um recurso HTTP nesta base, siga o trio de arquivos de `services/items/`.

## Versionamento

O prefixo de versão pertence ao bootstrap. O pacote de recurso recebe o subrouter já montado e registra caminhos relativos. O grupo v1 expõe health e items. O grupo v2 expõe o novo contrato de items. A raiz `/` continua redirecionando para `/api/v1/`.

Para lançar uma alteração incompatível, acrescente o contrato e o handler da nova versão, registre-os no grupo correspondente e mantenha o teste do contrato anterior. Para uma operação idêntica em duas versões, o mesmo registrador ou handler pode ser usado nos dois grupos. Um novo grupo passa a existir quando houver uma API para publicar nele.

## Como acrescentar um recurso

Para incluir, por exemplo, `GET /api/v1/projects/{id}`, espelhe o percurso de items.

1. Defina a resposta em `contracts/project.go` e o registro em `domain/entities/projects.entity.go`.
2. Crie `domain/repositories/projects/projects.interface.go` e `projects.repository.go`. Acrescente `Projects` ao container e instancie o repositório em `repositories.New`.
3. Em `services/projects/`, escreva `projects.service.go`, `projects.controller.go` e `projects.routes.go`. No service, obtenha `Projects` pelo container. No controller, traduza ausência em 404 e entrada inválida em 400.
4. Em `routes/routes.go`, chame `projects.Routes(v1)`. Adicione os testes em `tests/services/projects/`. O prefixo `/api/v1` já vem do bootstrap.
5. Ao adaptar o exemplo ao produto, atualize a fixture e os contratos de teste junto com o recurso. A definição das tabelas da aplicação segue o processo de migração do novo serviço.

## Variações da estrutura de referência

| Quando o novo domínio precisar de… | Local e forma |
| --- | --- |
| Uma fila ou um provedor de armazenamento | O serviço HTTP continua no pacote do recurso. Um cliente de integração com operações próprias pode ficar em `services/<provedor>/`. Uma interface de envio local pode viver em `<recurso>.interface.go`. |
| Um webhook | O controller interpreta o payload, o serviço processa o evento e um tipo exclusivo desse fluxo pode ficar em `<recurso>.entity.go`. Contratos compartilhados ficam em `contracts/`. |
| Rotas de um escopo específico | O registrador do recurso pode montar outro subrouter com `PathPrefix`, adicionar middleware com `Use` e registrar caminhos relativos a esse escopo. |
| Autenticação e autorização | A validação transversal vai em `middleware/`. O registrador aplica a política ao grupo e o controller encaminha o contexto validado à operação. |
| Idempotência, retentativas ou circuit breaker | A política fica próxima da fronteira protegida. Para escritas, defina escopo, persistência e semântica de repetição do recurso antes de aplicar a política. |
| Feature flags ou outros clientes compartilhados | Configure o cliente em `lib/` e suas chaves em `config/`. Os nomes de flags e decisões de negócio pertencem ao novo serviço. |
| Certificados, logs ou implantação por ambiente | Use `certs/` para material público de confiança, `docs/` para operação e `.github/workflows/` para CI e automação do próprio repositório. A base já inclui o fluxo de validação. |

Recursos de domínio, credenciais, nomes de provedores, filas e destinos de deploy são definidos pelo projeto que consumir a base.
