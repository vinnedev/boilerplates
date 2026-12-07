# helpers/

Coloque aqui operações pequenas que servem a mais de um recurso. No projeto de destino, `helpers/utils.go` reúne utilidades como escrita de respostas JSON. `helpers/validations.go` reúne validações reutilizáveis e a representação de erro HTTP. Na referência existem também utilidades de arquivo e de conversão de valores. Acrescente uma delas quando houver um chamador real.

**Contrato de erro.** A forma `RestError` da referência reúne `message`, `status` e `error`. Ao adotá-la, faça o status da resposta HTTP coincidir com o campo do corpo. Um ID inválido e um registro ausente são casos distintos. O controller escolhe o erro correspondente e o helper serializa a resposta. Valide dados antes de escrever os cabeçalhos e trate falhas de codificação.

**Limite do pacote.** Uma validação que exige consultar o banco ou interpretar o estado de um recurso pertence à operação em `services/<recurso>/`. Os helpers podem receber os valores a validar diretamente e devem poder ser testados isoladamente.

[Controllers que usam os helpers](../services/README.md) · [Testes de helpers](../tests/helpers/README.md) · [Mapa](../README.md)
