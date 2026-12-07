package routes

import (
	"example.com/microservice/services/health"
	"example.com/microservice/services/items"

	"github.com/gorilla/mux"
)

func SetupRoutes(v1, v2 *mux.Router) {
	health.Routes(v1)
	items.Routes(v1)
	items.RoutesV2(v2)
}
