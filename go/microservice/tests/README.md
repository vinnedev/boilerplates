# tests/

A referência concentra a suíte externa em `tests/` e espelha a responsabilidade testada. Os arquivos terminam em `_test.go`. O pacote de testes importa a API pública do recurso. Use entradas de tabela e `t.Run` para cenários equivalentes, fakes ou mocks para fronteiras externas e integração controlada para testar o acesso real a uma dependência.

| O que testar | Onde colocar no projeto de destino |
| --- | --- |
| Validador, função de utilidade, resposta de erro | [tests/helpers/](helpers/README.md) |
| Operação, serviço, adaptador ou contrato por versão | [tests/services/](services/README.md) |

Para validar o serviço criado, execute a partir do seu `go.mod` a verificação de formatação com `gofmt -l .`, seguida de `go vet ./...`, `go test -race ./...` e `go build ./...`. A lista de arquivos retornada por `gofmt -l` deve estar vazia. Se alguma integração exigir um banco, fila ou armazenamento, documente como provisionar a dependência de teste e informe quais cenários realmente rodaram.

[Roteiro de construção](../ROTEIRO.md) · [CI do serviço](../.github/workflows/README.md) · [Mapa](../README.md)
