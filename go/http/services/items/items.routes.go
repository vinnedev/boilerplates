package items

import (
	"net/http"

	"github.com/vinnedev/boilerplates/go/http/lib"
)

func Routes(router *lib.Router) {
	router.HandleFunc(http.MethodPost, "/items", handleCreate)
	router.HandleFunc(http.MethodGet, "/items", handleList)
	router.HandleFunc(http.MethodGet, "/items/{id}", handleGetByID)
}

func RoutesV2(router *lib.Router) {
	router.HandleFunc(http.MethodPost, "/items", handleCreateV2)
	router.HandleFunc(http.MethodGet, "/items", handleListV2)
	router.HandleFunc(http.MethodGet, "/items/{id}", handleGetByIDV2)
}
