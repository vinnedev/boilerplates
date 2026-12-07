package health

import (
	"net/http"

	"github.com/gorilla/mux"
)

func Routes(router *mux.Router) {
	router.HandleFunc("/health", handleHealthCheck).Methods(http.MethodGet)
}
