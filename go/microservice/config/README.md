# config/ — ambiente do serviço

Em `config/dotenv.go`, centralize a leitura por `GetEnv(chave, padrão)`. O valor explícito do processo tem precedência sobre o arquivo local `.env`. Em `config/env.go`, declare as opções e os acessores de que o serviço precisa. A normalização de CORS, por exemplo, pertence a `CorsAllowedOrigins()`, que converte a lista separada por vírgulas em origens individuais.

| Consumidor | Opções da referência que podem se aplicar |
| --- | --- |
| [Servidor HTTP](../cmd/README.md) | `PORT`, `ENV_MODE`, `ALLOWED_ORIGINS`. |
| [Logger](../lib/README.md) | `LOG_LEVEL`, `SERVICE_NAME`, `APP_VERSION` e ambiente. |
| [Persistência](../domain/repositories/README.md) | Com MySQL, `MYSQL_CONNECTION_STRING` e, conforme a implantação, `MYSQL_USE_SSL` e `MYSQL_USE_CA`. |
| Cliente externo | Chaves, endereços e nomes dos recursos que o novo projeto realmente utiliza. |

Na raiz do serviço, entregue `.env.sample` com chaves documentadas e valores locais ou substituíveis. Inclua `.env` no arquivo de exclusões do Git. Use um erro que identifique a chave quando faltar um valor obrigatório e preserve o sigilo do seu conteúdo.

**Conferência.** Teste precedência do ambiente, comportamento dos valores opcionais e tratamento de configuração inválida. O README operacional deve indicar quais opções cada modo de execução consome.

[Documentação operacional](../docs/README.md) · [Mapa](../README.md)
