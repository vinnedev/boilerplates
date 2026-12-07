package items

import (
	"net/http"

	"github.com/gorilla/mux"
)

func Routes(router *mux.Router) {
	router.HandleFunc("/items/{id}", handleGetByID).Methods(http.MethodGet)
}

func RoutesV2(router *mux.Router) {
	router.HandleFunc("/items/{id}", handleGetByIDV2).Methods(http.MethodGet)
}
