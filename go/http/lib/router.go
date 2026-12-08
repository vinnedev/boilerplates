package lib

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
)

type Router struct {
	mux       *http.ServeMux
	prefix    string
	policies  []func(http.Handler) http.Handler
	fallbacks map[int]http.Handler
}

func NewRouter(notFound, methodNotAllowed http.Handler) *Router {
	return &Router{
		mux: http.NewServeMux(),
		fallbacks: map[int]http.Handler{
			http.StatusNotFound:         notFound,
			http.StatusMethodNotAllowed: methodNotAllowed,
		},
	}
}

func (router *Router) Group(prefix string, policies ...func(http.Handler) http.Handler) *Router {
	return &Router{
		mux:       router.mux,
		prefix:    router.prefix + prefix,
		policies:  append(slices.Clip(router.policies), policies...),
		fallbacks: router.fallbacks,
	}
}

func (router *Router) HandleFunc(method, path string, handler http.HandlerFunc) {
	route := router.prefix + path
	if !strings.HasPrefix(route, "/") {
		panic(fmt.Sprintf("lib: route %q must start with a slash", route))
	}

	var guarded http.Handler = handler

	for _, policy := range slices.Backward(router.policies) {
		guarded = policy(guarded)
	}

	router.mux.Handle(method+" "+route, guarded)
}

func (router *Router) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	unmatched, pattern := router.mux.Handler(request)
	if pattern != "" {
		router.mux.ServeHTTP(writer, request)

		return
	}

	probe := &statusProbe{header: make(http.Header)}
	unmatched.ServeHTTP(probe, request)

	fallback, intercepted := router.fallbacks[probe.status]
	if !intercepted {
		unmatched.ServeHTTP(writer, request)

		return
	}

	if allowed := probe.header.Get("Allow"); allowed != "" {
		writer.Header().Set("Allow", allowed)
	}

	fallback.ServeHTTP(writer, request)
}

type statusProbe struct {
	header http.Header
	status int
}

func (probe *statusProbe) Header() http.Header {
	return probe.header
}

func (probe *statusProbe) WriteHeader(status int) {
	if probe.status != 0 {
		return
	}

	probe.status = status
}

func (probe *statusProbe) Write(body []byte) (int, error) {
	probe.WriteHeader(http.StatusOK)

	return len(body), nil
}
