# tests/helpers/

Espelhe os arquivos de produção que deseja exercitar, por exemplo `tests/helpers/utils_test.go` e `tests/helpers/validations_test.go`. Organize entradas e saídas em uma tabela quando apenas os dados mudarem entre os casos.

Para uma resposta JSON, use um gravador HTTP e confira o status, o tipo de conteúdo e os campos públicos. Para uma validação, cubra um valor aceito, um inválido e os casos em que ausência e valor zero têm significados diferentes. Esses testes precisam apenas da funcionalidade exportada por `helpers/`.

[Guia do código testado](../../helpers/README.md) · [Suíte do serviço](../README.md)
