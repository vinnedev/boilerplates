package health

import (
	"context"
	"errors"
	"net/http"

	"example.com/microservice/contracts"
	"example.com/microservice/helpers"
)

func handleHealthCheck(w http.ResponseWriter, r *http.Request) {
	if err := Check(r.Context()); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			helpers.RespondError(w, http.StatusGatewayTimeout, "health check timed out", "timeout")
			return
		}

		helpers.RespondError(w, http.StatusServiceUnavailable, "service unavailable", "unavailable")
		return
	}

	helpers.RespondJSON(w, http.StatusOK, contracts.HealthResponse{Status: "ok"})
}
