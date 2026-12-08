package health

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/vinnedev/boilerplates/go/http/contracts"
	"github.com/vinnedev/boilerplates/go/http/helpers"
)

var readinessStatuses = map[bool]int{
	true:  http.StatusOK,
	false: http.StatusServiceUnavailable,
}

func handleHealthCheck(writer http.ResponseWriter, request *http.Request) {
	if err := Check(request.Context()); err != nil {
		slog.ErrorContext(request.Context(), "health check failed", slog.String("error", err.Error()))
		helpers.RespondError(writer, request, http.StatusServiceUnavailable, "service unavailable")

		return
	}

	helpers.RespondJSON(writer, request, http.StatusOK, contracts.HealthResponse{Status: "ok"})
}

func handleLiveness(writer http.ResponseWriter, _ *http.Request) {
	writer.WriteHeader(http.StatusNoContent)
}

func handleReadiness(serving context.Context) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		err := Check(request.Context())
		if err != nil {
			slog.WarnContext(request.Context(), "readiness check failed", slog.String("error", err.Error()))
		}

		readiness := contracts.ReadinessResponse{
			Ready:    err == nil && serving.Err() == nil,
			Database: err == nil,
			Draining: serving.Err() != nil,
		}

		helpers.RespondJSON(writer, request, readinessStatuses[readiness.Ready], readiness)
	}
}
