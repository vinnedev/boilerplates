# Entidades de domínio

Voltar para a [arquitetura do módulo](../../README.md). Camadas relacionadas: [contratos](../../contracts/README.md), [serviços](../../services/README.md) e [repositórios](../repositories/README.md).

## Papel e nomes

`domain/entities` concentra modelos persistidos usados por repositórios SQL. A convenção observada é `<recurso>.entity.go`, todos no pacote `entities`. Entidades relacionadas podem ter arquivos próprios quando representam registros distintos.

Cada campo persistido usa tag `db` com o nome da coluna. A tag `json` pode existir para interoperabilidade interna, mas não transforma a entidade em contrato de API. Tipos anuláveis usam ponteiros. Datas usam `time.Time` ou ponteiro para `time.Time` conforme a nulidade. Campos sensíveis devem ser omitidos da serialização pública.

## Projeções observadas

A fonte contém projeções no mesmo arquivo de entidade, como uma variante sem senha, e uma estrutura de campos obrigatórios para validar inserção. Essas projeções são aceitáveis quando representam o mesmo recurso persistido e reduzem exposição de dados. Dê nomes explícitos, como `<Recurso>Without<Campo>` ou `<Recurso>NotNull`, somente quando a necessidade for real.

Não coloque `http.Request`, `http.ResponseWriter`, regras de rota, consultas SQL ou clientes de integração em entidades. Para uma forma pública diferente, crie ou atualize um [contrato](../../contracts/README.md). Para leitura e escrita, declare a interface em [repositórios](../repositories/README.md).

## Escolhas ao iniciar do zero

Use a entidade para refletir o esquema que realmente existe. Não replique grafia histórica, campos de um domínio não relacionado ou tags desnecessárias apenas porque foram vistos na fonte. Sempre preserve a separação entre valor zero e ausência quando isso for importante para inserção, atualização ou resposta.
