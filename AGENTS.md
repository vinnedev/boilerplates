# Como interpretar este repositório

Este catálogo contém convenções de arquitetura em Markdown. Os caminhos terminados em `.go`, arquivos de ambiente e workflows citados no texto descrevem o que criar no projeto de destino.

## Quando o pedido for criar ou alterar um serviço Go

1. Identifique o diretório de destino e o caminho do módulo. Leia o [mapa Go](go/microservice/README.md) e o [roteiro](go/microservice/ROTEIRO.md). Consulte as [boas práticas](go/BOAS-PRATICAS.md) e as [decisões de estilo](go/DECISOES-DE-ESTILO.md) para implementar e revisar o código. Siga os links das camadas envolvidas antes de propor a árvore de arquivos.
2. Use os requisitos do domínio para escolher recursos, contratos e políticas. Reproduza as fronteiras, nomes de arquivos e pontos de montagem descritos no mapa. Em um serviço existente, leia primeiro as instruções e a composição já adotadas por ele.
3. Implemente no diretório de destino. Preserve os arquivos Markdown do catálogo como referência. Ao finalizar, confira os contratos pela entrada HTTP e informe o que foi executado.
4. Para tarefas de criação, evolução ou conferência, use os [prompts](go/microservice/PROMPTS.md).

## Quando o pedido for manter o catálogo

Edite o Markdown na pasta que representa a responsabilidade afetada. Atualize os links no mapa, no roteiro e nos guias vizinhos se o percurso mudar. Diferencie a convenção observada, as variações existentes e extensões propostas. Use UTF-8 e exemplos de domínio substituíveis.
