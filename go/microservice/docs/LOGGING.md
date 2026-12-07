# Logs HTTP

A configuração do logger fica em `lib/logger.go`. Defina `SERVICE_NAME` para identificar o serviço e `APP_VERSION` para identificar o build. Use `ENV_MODE` para indicar o ambiente e `LOG_LEVEL` para selecionar o nível mínimo emitido.

Com `ENV_MODE=development` ou `dev`, a saída é formatada para o terminal. Os demais ambientes emitem JSON. Respostas HTTP 5xx são registradas no nível de erro.

O middleware em `middleware/logging.go` registra método, caminho, status, duração e tamanho da resposta. Uma chamada pode fornecer `X-Request-ID` e `X-Correlation-ID`. Quando ambos faltam, o serviço gera um identificador e usa o mesmo valor para a correlação. Os cabeçalhos de resposta permitem localizar a requisição nos logs.

```sh
curl -i -H 'X-Correlation-ID: demo-42' http://localhost:8080/api/v2/items/1
docker compose logs app | grep demo-42
```

Em integrações de saída, encaminhe o identificador de correlação para relacionar as chamadas dos dois serviços.
