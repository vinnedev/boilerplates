# Microsserviço Go

Uma API HTTP com dois contratos para consultar o mesmo item. Use o caminho de `items` como molde para um novo recurso. O banco de desenvolvimento começa com o item `1`, de nome `example`.

## Executar

Na pasta que contém `go.mod`, copie a configuração de exemplo e suba o serviço com MySQL.

```sh
cp .env.sample .env
docker compose up --build -d
curl -fsS http://localhost:8080/api/v1/health
curl -fsS http://localhost:8080/api/v1/items/1
curl -fsS http://localhost:8080/api/v2/items/1
```

Para executar o binário no host, suba apenas o banco com `docker compose up -d --wait db` e rode `go run ./cmd` a partir da raiz do módulo. A porta padrão da API é 8080. O Compose publica o MySQL em `127.0.0.1:3307`. Ao trocar a porta ou a senha do banco no ambiente local, ajuste também a DSN usada pelo processo no host. A fixture em `tests/fixtures/items.sql` é carregada na inicialização de um volume MySQL novo.

## Rotas

| Método e caminho | Resultado esperado |
| --- | --- |
| `GET /` | Redireciona para `/api/v1/`. |
| `GET /api/v1/` e `GET /api/v2/` | Identificam a versão atendida. |
| `GET /api/v1` e `GET /api/v2` | Redirecionam para a raiz da respectiva versão com barra final. |
| `GET /api/v1/health` | Indica se a dependência SQL responde. |
| `GET /api/v1/items/1` | `{"id":1,"name":"example"}` |
| `GET /api/v2/items/1` | `{"data":{"id":1,"name":"example"}}` |
| `GET /api/v2/health` e `GET /api/v3/items/1` | 404. Só os recursos registrados em cada versão ficam disponíveis. |

As duas versões consultam o mesmo serviço e repositório. Um ID inválido resulta em 400. Um ID válido ausente resulta em 404.

## Validar

Com Go instalado, a partir da pasta deste README, rode os comandos abaixo.

```sh
go vet ./...
go test -race ./...
go build ./...
```

Para exercitar o acesso real ao MySQL e os contratos das duas versões, use os valores de desenvolvimento do `.env.sample`.

```sh
docker compose up -d --wait db
MYSQL_CONNECTION_STRING='app:local-example@tcp(127.0.0.1:3307)/app' RUN_DB_TESTS=1 go test -race -count=1 ./...
```

Para encerrar o ambiente, use `docker compose down`.

## Estender a base

O [mapa de arquitetura](docs/arquitetura.md) acompanha uma requisição do router à linha do banco e indica onde colocar novos módulos. As [convenções para implementação](AGENTS.md) orientam a criação de serviços a partir do exemplo. Os [campos de log](docs/LOGGING.md) permitem relacionar chamadas entre serviços.
