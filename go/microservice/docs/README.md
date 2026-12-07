# docs/

No serviço de destino, deixe no README da raiz os pré-requisitos, a configuração local e os comandos para iniciar e testar. Registre as rotas públicas por versão com exemplos de entrada, resposta e erro. Assim o consumidor sabe qual contrato está usando.

Para operação, siga a convenção `docs/LOGGING.md`: descreva a configuração do logger, os formatos por ambiente, os nomes dos campos e como procurar uma chamada pelo request ID ou correlation ID. Indique quais cabeçalhos a API aceita, gera e devolve. Descreva o comportamento que o middleware realmente implementa.

Se o projeto usar Docker, documente as portas do processo e do Compose, as dependências locais e os comandos de encerramento. Mantenha o README e os exemplos da API sincronizados com os testes de contrato.

[Middleware](../middleware/README.md) · [Infraestrutura compartilhada](../lib/README.md) · [Testes](../tests/README.md) · [Mapa](../README.md)
