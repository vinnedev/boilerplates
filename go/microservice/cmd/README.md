# cmd/ — inicialização do processo

**Arquivo no destino:** `cmd/main.go`, pacote `main`. Monte o serviço na seguinte ordem.

1. Leia a [configuração](../config/README.md) e inicialize os [logs](../lib/README.md). Defina a porta e o prazo de encerramento. A referência usa 8080 como porta padrão e aceita a flag `-graceful-timeout`.
2. Crie o `mux.Router` com `StrictSlash(true)`, configure o tratamento de rota desconhecida, as origens CORS e o [middleware de requisição](../middleware/README.md). Registre `GET /` apontando para `/api/v1/`.
3. Monte o primeiro grupo com `router.PathPrefix("/api/v1").Subrouter()`. O `GET /` registrado nesse grupo atende a raiz versionada. Entregue o grupo ao [registro central](../routes/README.md).
4. Para publicar a v2, crie **no mesmo router raiz** o grupo `router.PathPrefix("/api/v2").Subrouter()`. A v2 fica no mesmo nível da v1. Aplique a mesma convenção de raiz versionada e passe ambos os grupos a `routes.SetupRoutes(v1, v2)`.
5. Configure o `http.Server` com timeouts de leitura, escrita e inatividade. Inicie o listener, aguarde `SIGINT` ou `SIGTERM` e encerre as requisições em andamento com `Shutdown(ctx)` dentro do prazo.

**Conferência.** Teste o redirecionamento da raiz, as barras finais das duas versões, um recurso conhecido e uma versão ausente. A lista de recursos e métodos fica em [routes/](../routes/README.md) e [services/](../services/README.md).

[Mapa da arquitetura](../README.md)
