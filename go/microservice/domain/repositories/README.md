# Repositórios

Voltar para a [arquitetura do módulo](../../README.md). Camadas relacionadas: [entidades](../entities/README.md), [serviços](../../services/README.md), [configuração](../../config/README.md) e [biblioteca compartilhada](../../lib/README.md).

## Container central

`domain/repositories/repositories.go` reúne interfaces no `Container`. `Options` recebe exatamente `WriterSqlx` e `ReaderSqlx`; `New(opts Options)` instancia cada adaptador SQL e o atribui ao campo correspondente do container. `lib.UseSqlx` é o ponto de composição que prepara as conexões e devolve esse container aos serviços.

Leituras usam `ReaderSqlx` e escritas usam `WriterSqlx`. Quando a topologia tiver uma única conexão, ambos podem apontar ao mesmo banco. A separação de opções continua preservada para permitir evolução sem alterar o serviço.

## Repositório por recurso

Cada recurso persistido tem o diretório `domain/repositories/<recurso>/`, com `<recurso>.interface.go` e `<recurso>.repository.go`. O pacote termina em `_rep`, conforme a fonte, por exemplo `<recurso>_rep`. A interface recebe `context.Context` em toda operação de I/O e expõe tipos de `domain/entities`.

O adaptador SQL concreto é privado e se chama `repoSqlx`. A fábrica pública é `NewSqlxRepository(writer, reader)`, recebe as conexões separadas e retorna a interface consumida pelo container. A interface é a dependência do serviço. O tipo SQL não atravessa essa fronteira.

As operações observadas incluem criação, leitura por identificador, leitura de coleção, atualização e remoção. Os nomes históricos não são todos uniformes, incluindo grafias antigas em algumas buscas. Em um recurso novo, escolha nomes corretos e consistentes. Preserve o nome existente apenas quando houver compatibilidade a manter.

## SQL e erros

Consultas recebem valores por parâmetros, nunca por concatenação de entrada do cliente. Se uma atualização aceitar seleção de campos, o serviço ou repositório precisa limitar as chaves a uma lista conhecida antes de formar SQL. Uma consulta sem resultado deve manter a causa para que o serviço e o controlador diferenciem ausência de falha de infraestrutura.

O repositório não decide resposta HTTP nem abre conexão por operação. Ele propaga erro com contexto suficiente para diagnóstico, sem incluir segredo ou dados sensíveis. A configuração, TLS, pool e ciclo de vida são responsabilidades de [lib](../../lib/README.md) e [config](../../config/README.md).

## Relação com versões

v1 e v2 compartilham entidade, interface e adaptador quando a persistência não mudou. Mudança de contrato HTTP não justifica duplicar repositório. Uma alteração real de armazenamento deve ser refletida primeiro na entidade e interface, então registrada em `Container` e composta por `New`.
