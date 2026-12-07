# certs/

Reserve esta pasta do serviço para material **público de confiança** quando um cliente precisar validar uma cadeia que não esteja disponível no ambiente. Na referência, o cliente do banco pode carregar uma autoridade certificadora de um arquivo PEM ao configurar TLS.

No projeto de destino, documente qual dependência exige a CA, como o arquivo chega ao contêiner e como o cliente o localiza. Exercite esse caminho no binário empacotado. Senhas, chaves privadas e tokens entram pela configuração segura do ambiente. Um serviço que já confia nas autoridades do sistema pode usar o trust store do ambiente.

[Cliente de infraestrutura](../lib/README.md) · [Configuração](../config/README.md) · [Mapa](../README.md)
