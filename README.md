# Boilerplates

Styleguides de arquitetura para usar como contexto ao pedir a uma LLM que crie um projeto. Cada pasta do catálogo descreve uma arquitetura. Dentro dela, os guias ocupam as mesmas pastas que o código vai ocupar no projeto de destino.

| Quero… | Por onde começar |
| --- | --- |
| Criar um microsserviço em Go | [Mapa da arquitetura Go](go/microservice/README.md) |
| Acompanhar a implementação do zero até os testes | [Roteiro de construção](go/microservice/ROTEIRO.md) |
| Copiar um prompt, acrescentar um recurso ou revisar uma entrega | [Prompts de trabalho](go/microservice/PROMPTS.md) |
| Consultar o estilo Go na implementação e na revisão | [Boas práticas](go/BOAS-PRATICAS.md) · [Decisões de estilo](go/DECISOES-DE-ESTILO.md) |
| Entender como v1 e v2 convivem | [Montagem e registro das rotas](go/microservice/routes/README.md) |

## Como usar

Leia também as [instruções para agentes](AGENTS.md). Abra este catálogo e o diretório do novo serviço no contexto da LLM. Se ela trabalha com repositórios remotos, dê acesso de leitura a este repositório privado. Copie o prompt de criação e preencha o módulo, o domínio, as operações e o destino. A LLM percorre os guias e escreve a implementação no destino informado.

Para orientar uma alteração pequena, envie o guia da camada correspondente junto do mapa. Por exemplo, ao mudar um contrato da v2, use os guias de [rotas](go/microservice/routes/README.md), [contratos](go/microservice/contracts/README.md) e [testes](go/microservice/tests/README.md).
