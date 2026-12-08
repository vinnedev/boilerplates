package middleware

import (
	"net/http"
	"slices"
)

func Chain(handler http.Handler, policies ...func(http.Handler) http.Handler) http.Handler {
	for _, policy := range slices.Backward(policies) {
		handler = policy(handler)
	}

	return handler
}
