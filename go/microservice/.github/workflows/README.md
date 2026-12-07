# .github/workflows/

No projeto de destino, mantenha aqui os workflows do próprio microsserviço. A referência tem uma validação de Go e segurança em pull requests e automações distintas de desenvolvimento e produção. Separe a verificação do código da publicação do serviço.

**Validação.** Configure a versão do Go a partir do módulo, confira a formatação e rode vet, testes e build no diretório de `go.mod`. Se houver integração com MySQL ou outro provedor, provisione uma instância de teste ou um substituto apropriado ao cenário. Os testes HTTP por versão devem exercitar o binário ou o router real.

**Publicação.** Quando houver um destino de deploy definido, documente branch ou evento, construção de imagem, registro, ambiente e origem das credenciais daquele serviço. Os nomes dos workflows, provedores e ambientes dependem da infraestrutura solicitada. Uma mudança na v2 pode ser entregue no mesmo binário que continua atendendo a v1.

[Testes](../../tests/README.md) · [Documentação operacional](../../docs/README.md) · [Mapa](../../README.md)
