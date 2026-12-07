# Contratos HTTP

Voltar para a [arquitetura do módulo](../README.md). Camadas relacionadas: [serviços](../services/README.md), [entidades](../domain/entities/README.md), [repositórios](../domain/repositories/README.md) e [helpers](../helpers/README.md).

## Responsabilidade

`contracts` contém estruturas públicas de entrada e saída usadas pelos controladores e clientes HTTP. Na referência, um arquivo reúne os estados tipados, estruturas aninhadas, solicitações de criação e atualização e respostas de lista referentes ao mesmo assunto. A mesma prática se aplica a um novo recurso em `contracts/<recurso>.go`.

Um contrato pode modelar solicitação, resposta, enum de estado, paginação ou payload de integração. Tags JSON definem a forma pública. Em atualizações parciais, use ponteiros quando a ausência tiver significado diferente de zero, falso ou texto vazio. A tag `omitempty` controla a omissão na serialização. O controlador decodifica e valida a solicitação. O serviço recebe uma estrutura já interpretada e retorna uma forma que o controlador possa converter em resposta.

## Separação de entidades

Contrato não é entidade de banco. Não exponha automaticamente `domain/entities` no HTTP: campos internos, credenciais, dados de auditoria e nomes de coluna não pertencem necessariamente ao cliente. A projeção segura e mínima é um contrato próprio, mesmo quando os campos se parecem.

O formato de erro observado fica em `helpers.RestError`, com `message`, `status` e `error`, e é enviado por helpers de resposta. Novos contratos de sucesso não devem mudar essa forma de erro sem uma decisão compatível de API.

## Versionamento

v1 usa os contratos compatíveis existentes. Se v2 realmente exigir corpo incompatível, crie um contrato irmão em `contracts`, por exemplo `contracts/<recurso>.v2.go`, e faça o controlador v2 transformar o resultado compartilhado para ele. Esse arquivo é opcional. Não o crie quando a forma pública não muda. A montagem v2 fica em [serviços](../services/README.md) e [rotas](../routes/README.md).

Não crie diretórios de versão para contratos se o único propósito for duplicar tipos idênticos. Não inclua segredo, token, senha, URL assinada persistente ou detalhe de infraestrutura em uma resposta pública por padrão.
