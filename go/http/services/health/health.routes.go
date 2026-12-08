package health

import (
	"context"
	"net/http"

	"github.com/vinnedev/boilerplates/go/http/contracts"
	"github.com/vinnedev/boilerplates/go/http/lib"
)

func Routes(router *lib.Router) {
	router.HandleFunc(http.MethodGet, "/health", handleHealthCheck)
}

func Probes(serving context.Context, router *lib.Router) {
	router.HandleFunc(http.MethodGet, contracts.LivenessPath, handleLiveness)
	router.HandleFunc(http.MethodGet, contracts.ReadinessPath, handleReadiness(serving))
}
