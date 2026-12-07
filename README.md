# Boilerplates

Bases de código para criar serviços com a mesma organização de pastas, convenções de nomes e fluxo de execução. Cada base tem seu próprio módulo, instruções e testes.

| Base | O que você encontra |
| --- | --- |
| [Microsserviço Go](go/microservice/) | API HTTP com grupos v1 e v2, um recurso de exemplo, repositórios SQL, MySQL local e testes de contrato. |

## Criar um serviço

Na raiz de um clone deste repositório, execute com Git, Go e Python 3.8 ou superior. Escolha um diretório que ainda não existe.

```sh
python3 scripts/new-go-service.py github.com/vinnedev/catalogo ../catalogo
cd ../catalogo
cp .env.sample .env
docker compose up --build -d
curl -fsS http://localhost:8080/api/v1/items/1
curl -fsS http://localhost:8080/api/v2/items/1
```

O gerador extrai a base Go do commit local `HEAD`, atualiza o caminho do módulo e os imports e leva junto as instruções e a CI do serviço. Defina `SERVICE_NAME` no `.env` para identificar o novo serviço nos logs. O diretório gerado pode ser versionado como um repositório independente.

## Usar a base com uma LLM

Após gerar o serviço, abra a pasta dele e adapte este pedido.

> Leia o AGENTS.md, docs/arquitetura.md e o fluxo completo de items, da rota ao repositório. Implemente o recurso **[nome]** para **[caso de uso]**, com **[método, rota, versão e contrato]**. Siga a disposição das pastas, os nomes dos arquivos e a composição de dependências do exemplo. Mostre quais arquivos implementam cada etapa e rode os testes das versões afetadas.

Para consultar a referência diretamente no monorepo, comece pelas [instruções do módulo](go/microservice/AGENTS.md) e pelo [mapa de arquitetura](go/microservice/docs/arquitetura.md).
