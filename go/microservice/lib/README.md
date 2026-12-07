# lib/ — clientes compartilhados

O pacote `lib` fornece a infraestrutura que vários recursos usam. Os [serviços](../services/README.md) obtêm o cliente ou o container por esse pacote. Consultas e regras de cada recurso permanecem nos seus próprios pacotes.

| Arquivo no destino | Responsabilidade |
| --- | --- |
| `logger.go` | `InitializeLogger()` configura zerolog com nível, serviço, ambiente e versão. A referência usa saída de console em desenvolvimento e JSON em produção. `WithRequestContext(...)` acrescenta os identificadores e o contexto HTTP. |
| `sqlx.go` | Para um serviço SQL, `UseSqlx()` é o ponto de acesso a `*repositories.Container`. Inicialize e reutilize o pool. Passe os handles a `repositories.New` por meio de `repositories.Options{ReaderSqlx, WriterSqlx}`. O mesmo pool pode ocupar os dois papéis. |
| Arquivo do cliente específico | Coloque aqui inicialização de SDKs ou clientes transversais, como um cliente de feature flags, quando o novo serviço consumir essa dependência. |

A implementação de origem usa inicialização protegida por `sync.Once` e retorna o container diretamente. Para um novo serviço que precise responder a falhas de configuração ou conexão durante uma chamada, a assinatura pode ser `UseSqlx() (*repositories.Container, error)`. Nesse caso, propague o erro ao serviço e permita nova tentativa após falha transitória. As duas formas mantêm o mesmo limite entre acesso ao pool e implementação das consultas.

Defina o tamanho e os timeouts do pool e use os parâmetros TLS do [ambiente](../config/README.md). Se houver CA própria, siga o [guia de certificados](../certs/README.md). Para a montagem do container e de cada implementação, siga o [guia de repositórios](../domain/repositories/README.md).

[Middleware de requisição](../middleware/README.md) · [Mapa](../README.md)
