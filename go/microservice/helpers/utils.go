package helpers

import (
	"encoding/json"
	"net/http"

	"example.com/microservice/contracts"
	"example.com/microservice/lib"
)

func RespondJSON(w http.ResponseWriter, status int, value any) {
	body, err := json.Marshal(value)
	if err != nil {
		lib.Logger.Error().Err(err).Msg("marshal JSON response")
		writeJSON(w, http.StatusInternalServerError, []byte(`{"message":"internal server error","status":500,"error":"internal_error"}`))
		return
	}

	writeJSON(w, status, body)
}

func writeJSON(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	if _, err := w.Write(body); err != nil {
		lib.Logger.Error().Err(err).Msg("write JSON response")
	}
}

func RespondError(w http.ResponseWriter, status int, message, errorCode string) {
	RespondJSON(w, status, contracts.ErrorResponse{
		Message: message,
		Status:  status,
		Error:   errorCode,
	})
}
