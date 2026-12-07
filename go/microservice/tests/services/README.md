# tests/services/

Crie `tests/services/<recurso>/` com arquivos como `<recurso>_test.go` ou `<recurso>_service_test.go`. Escolha o limite conforme o comportamento. Teste o serviço diretamente para uma regra de negócio. Para método, versão, parâmetros e status, envie a requisição pelo router configurado. Para persistência real, use uma fixture do ambiente de integração.

## Matriz mínima para uma operação que muda da v1 para a v2

| Chamada no serviço criado | O que a asserção deve demonstrar |
| --- | --- |
| Recurso existente na v1 | O mesmo método e URL continuam devolvendo o formato publicado na v1. |
| Mesmo recurso na v2 | A resposta satisfaz o contrato novo, inclusive o nome e o tipo dos campos. |
| ID inválido e ID válido ausente | O controller distingue falha de entrada (400) de recurso inexistente (404). |
| Operação exclusiva da v1 chamada pela v2 | A rota está isolada e devolve 404. |
| Versão desconhecida ou método incorreto | O router devolve 404 ou 405 conforme o caso. |
| Endpoint protegido, quando aplicável | Falta de identidade e falta de permissão são tratadas conforme a política declarada. |

Ao provar o versionamento, use o registro real dos handlers. Inclua uma prova que alcance os prefixos montados em `cmd/main.go`, como uma chamada HTTP à aplicação iniciada. Um teste que monta prefixos próprios pode passar mesmo que o bootstrap do serviço esteja incorreto.

[Registro das rotas](../../routes/README.md) · [Contratos](../../contracts/README.md) · [Serviços](../../services/README.md) · [Suíte](../README.md)
