# Go · Boas práticas

Síntese em português das recomendações auxiliares do Google para decidir como escrever e revisar código Go. A fonte discute alternativas e situações em que cada uma se aplica. [Google · Go Style Best Practices](https://google.github.io/styleguide/go/best-practices)

| Ao trabalhar em… | Orientação aplicada ao microsserviço | Seção original |
| --- | --- | --- |
| Nomes | Leia a chamada junto com o pacote e o receiver. Se eles já identificam o recurso, encurte o nome da operação. | [Nomes de funções e métodos](https://google.github.io/styleguide/go/best-practices#function-and-method-names) |
| Erros | Ao envolver uma falha, acrescente a operação que explica o problema. Em geral, deixe o log para a camada que decide como tratar o erro. | [Contexto](https://google.github.io/styleguide/go/best-practices#adding-information-to-errors) · [Logs](https://google.github.io/styleguide/go/best-practices#logging-errors) |
| Inicialização | Leve erros de configuração até o ponto de entrada, onde uma mensagem pode indicar o que corrigir. | [Inicialização](https://google.github.io/styleguide/go/best-practices#program-initialization) |
| Construção de dependências | Use campos nomeados quando parâmetros puderem ser confundidos. No container local, isso torna visíveis os papéis de leitor e escritor. | [Estruturas de opções](https://google.github.io/styleguide/go/best-practices#option-structure) |
| Interfaces | Descreva o comportamento que o consumidor precisa. Crie operações adicionais quando existir um uso concreto. | [Projeto de interfaces](https://google.github.io/styleguide/go/best-practices#designing-effective-interfaces) |
| Testes de aceitação | Exercite o transporte real quando o contrato depende dele. Para v1/v2, uma chamada HTTP verifica prefixo, status e JSON juntos. | [Testes de aceitação](https://google.github.io/styleguide/go/best-practices#acceptance-testing) · [Transporte](https://google.github.io/styleguide/go/best-practices#use-real-transports) |

Outras seções da fonte tratam de [estado global](https://google.github.io/styleguide/go/best-practices#global-state), [declaração de variáveis](https://google.github.io/styleguide/go/best-practices#variable-declarations), [imports](https://google.github.io/styleguide/go/best-practices#imports) e [documentação](https://google.github.io/styleguide/go/best-practices#documentation).

Aplique na [composição dos repositórios](microservice/domain/repositories/README.md), nos [serviços](microservice/services/README.md) e nos [testes HTTP](microservice/tests/services/README.md). Para convenções de linguagem, consulte as [decisões de estilo](DECISOES-DE-ESTILO.md).
