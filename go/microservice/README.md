# Styleguide de microsserviços em Go

Siga este mapa para construir o serviço em outro diretório. Cada link abre o guia da pasta correspondente. A árvore abaixo mostra os arquivos que a LLM deve **criar no destino**, conforme os requisitos do domínio. Comece pelo [roteiro de construção](ROTEIRO.md) ou copie um dos [prompts](PROMPTS.md).

## Mapa das responsabilidades

| Pasta | Decisão que ela concentra |
| --- | --- |
| [cmd/](cmd/README.md) | Inicialização do servidor, middleware global, prefixos de versão e encerramento. |
| [config/](config/README.md) | Ambiente, valores padrão e configuração dos clientes. |
| [routes/](routes/README.md) | Quais recursos cada versão publica. |
| [services/](services/README.md) | Método e caminho relativos, controller HTTP e operação de negócio, juntos por recurso. |
| [contracts/](contracts/README.md) | Representação pública de pedidos, respostas, estados e eventos. |
| [domain/entities/](domain/entities/README.md) | Representação persistida e correspondência entre campos e colunas. |
| [domain/repositories/](domain/repositories/README.md) | Interfaces, SQL por recurso e composição do container. |
| [lib/](lib/README.md) | Pool e clientes compartilhados, logger e criação do container. |
| [middleware/](middleware/README.md) | Políticas transversais e por grupo de rotas. |
| [helpers/](helpers/README.md) | Respostas, validações e utilidades reutilizadas. |
| [tests/](tests/README.md) | Suíte externa por responsabilidade, contratos v1/v2 e integração. |
| [certs/](certs/README.md) · [docs/](docs/README.md) · [.github/workflows/](.github/workflows/README.md) | Confiança TLS quando necessária, operação do serviço e CI. |

## Árvore esperada no destino

```text
.
├── go.mod
├── go.sum
├── README.md
├── .env.sample
├── .gitignore
├── cmd/main.go
├── config/{dotenv.go,env.go}
├── routes/routes.go
├── services/<recurso>/
│   ├── <recurso>.routes.go
│   ├── <recurso>.controller.go
│   └── <recurso>.service.go
├── contracts/<contrato>.go
├── domain/
│   ├── entities/<recurso>.entity.go
│   └── repositories/
│       ├── repositories.go
│       └── <recurso>/{<recurso>.interface.go,<recurso>.repository.go}
├── lib/{logger.go,sqlx.go}
├── middleware/logging.go
├── helpers/{utils.go,validations.go}
├── tests/
│   ├── helpers/<utilidade>_test.go
│   └── services/<recurso>/<recurso>_test.go
└── docs/LOGGING.md
```

Substitua `<recurso>` pelo nome do domínio e `<contrato>` pelo assunto do contrato. A notação entre chaves reúne arquivos irmãos. O exemplo contempla um serviço HTTP com persistência SQL. Se houver empacotamento em contêiner, acrescente `Dockerfile` e `docker-compose.yaml` na raiz. Certificados e workflows entram conforme o ambiente. Cada pasta do catálogo contém instruções para compor essa árvore.

## Como o código se conecta

**Ao iniciar**, `cmd/main.go` monta o router Gorilla Mux. A referência monta `/api/v1` e chama `routes.SetupRoutes(v1)`. Para expor duas versões, monte também `/api/v2` como grupo irmão e passe ambos a `SetupRoutes(v1, v2)`. O agregador chama os registradores de cada recurso nos grupos que devem expô-lo. O guia de [rotas](routes/README.md) cobre os casos de contrato igual, diferente e exclusivo de uma versão.

**Ao atender a requisição**, o handler de `<recurso>.controller.go` interpreta a entrada, chama a operação em `<recurso>.service.go` e traduz o resultado para o contrato HTTP. Quando a operação usa SQL, ela obtém a interface do recurso pelo container retornado por `lib.UseSqlx()`. O adaptador consulta o banco com o contexto recebido e devolve a entidade ou o erro.

**Ao montar a persistência**, `lib/sqlx.go` fornece leitor e escritor a `repositories.New(opts Options)`. Esse construtor instancia cada implementação com `NewSqlxRepository(writer, reader)` e preenche um campo tipado em `repositories.Container`. O controller e o router desconhecem o SQL. Outra representação HTTP do mesmo recurso pode reaproveitar a operação inteira.

## Convenções de escrita

Para decisões de implementação, consulte as [boas práticas do Google aplicadas ao serviço](../BOAS-PRATICAS.md) e as [decisões de estilo com as convenções locais](../DECISOES-DE-ESTILO.md).

- Use pacotes de recurso em inglês, diretórios compostos em `snake_case` e arquivos com o papel depois do ponto. Por exemplo, o pacote `purchase_orders` pode conter `purchase_orders.controller.go`.
- Exporte o que outro pacote chama, como `Routes`, `New` e as operações públicas. Prefira handlers privados `handle<Operação>` e implementação SQL privada `repoSqlx`. A forma predominante dos repositórios usa o sufixo de pacote `_rep`.
- Valide nas bordas, retorne cedo nos erros e deixe o caminho de sucesso legível. Transmita o contexto da chamada ao I/O e preserve causas Go que o chamador precise distinguir. Use tipos concretos para contratos e entidades, com as tags correspondentes.
- Mantenha os arquivos em UTF-8 e o código autoexplicativo. Documente decisões operacionais em Markdown e use `gofmt` no código criado.
- Acrescente providers, políticas de autorização, filas e outros adaptadores conforme os requisitos do novo domínio. Os guias de camada registram as variações observadas para orientar essa escolha.

[Implementar passo a passo](ROTEIRO.md) · [Pedir a criação ou a revisão a uma LLM](PROMPTS.md)
