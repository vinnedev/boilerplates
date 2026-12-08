package routes

import (
	"github.com/vinnedev/boilerplates/go/http/lib"
	"github.com/vinnedev/boilerplates/go/http/services/health"
	"github.com/vinnedev/boilerplates/go/http/services/items"
)

func SetupRoutes(v1, v2 *lib.Router) {
	health.Routes(v1)
	items.Routes(v1)
	items.RoutesV2(v2)
}
