# Prompts para usar o styleguide

Indique onde a LLM pode ler este catálogo e onde deve escrever o serviço. Substitua os campos entre colchetes. O [mapa](README.md) localiza as camadas e o [roteiro](ROTEIRO.md) estabelece a sequência de implementação.

## Criar o serviço em um único pedido

> Use o catálogo em **[caminho ou repositório do styleguide]** como referência de arquitetura. Implemente em **[diretório de destino]** o módulo Go **[caminho do módulo]**, chamado **[nome]**, para **[objetivo do serviço]**.
>
> As operações são **[versão, método, rota, entrada, saída e erros]**. A persistência e as integrações necessárias são **[requisitos]**. As regras de acesso são **[quem pode chamar o quê]**.
>
> Leia AGENTS.md na raiz do catálogo, go/microservice/README.md e go/microservice/ROTEIRO.md. Consulte go/BOAS-PRATICAS.md e go/DECISOES-DE-ESTILO.md para as decisões de escrita e revisão. Siga os links das pastas que participam das operações. Antes de editar, identifique a árvore esperada e trace uma operação desde o subrouter de versão até a resposta. Em seguida, implemente no destino. Preserve a divisão routes/controller/service por recurso, as interfaces e o container dos repositórios, os contratos e os testes descritos nos guias. Use os nomes do meu domínio. Se houver v1 e v2, registre-as separadamente e preserve o contrato anterior.
>
> Ao terminar, execute as validações do roteiro. Mostre o caminho de uma requisição pelos arquivos efetivamente criados e os resultados dos testes HTTP por versão.

## Acrescentar um recurso ao serviço existente

> Acrescente **[recurso/operação]** em **[serviço de destino]** seguindo **[catálogo]/go/microservice/ROTEIRO.md** e os guias das camadas envolvidas. Comece por um recurso do próprio destino e use o mesmo ponto de registro. O contrato é **[versão, método, rota, entrada, resposta e falhas]**. Preserve as rotas e contratos já publicados. Entregue a alteração e os testes do recurso.

## Publicar uma v2 que mantém a v1 em funcionamento

> No serviço **[destino]**, a rota v1 **[método e caminho]** hoje retorna **[contrato atual]**. A v2 deve retornar **[novo contrato]**. Leia os guias de cmd, routes, services, contracts e tests no catálogo **[caminho]**. Monte v2 como grupo irmão de v1. Registre na v2 apenas as operações previstas. Reaproveite o serviço e o repositório quando a regra de negócio for a mesma. Teste as duas URLs pelo router e demonstre que a resposta da v1 permaneceu compatível.

## Conferir se a arquitetura foi seguida

> Compare **[diretório do serviço]** com o mapa e o roteiro em **[catálogo]/go/microservice/**. Rastreie **[operação]** da entrada HTTP ao repositório e de volta ao contrato. Confira a árvore, os nomes dos arquivos, o registro por versão, os limites das camadas e os testes. Para cada divergência, cite o arquivo real, o guia aplicável, o efeito e a menor correção. Use também os resumos do Google em go/BOAS-PRATICAS.md e go/DECISOES-DE-ESTILO.md, observando as convenções locais explícitas. Distinga extensões previstas nos guias de desvios que quebram a convenção.
