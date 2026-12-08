package middleware

import (
	"net/http"
	"strings"
)

const (
	anyOrigin        = "*"
	preflightMaxAge  = "600"
	corsAllowMethods = "GET, HEAD, POST, PUT, PATCH, DELETE, OPTIONS"
	corsAllowHeaders = "Authorization, Content-Type, " + HeaderRequestID + ", " + HeaderCorrelationID
	corsExposed      = "Location, " + HeaderRequestID + ", " + HeaderCorrelationID
)

func CORS(allowedOrigins []string) func(http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		allowed[strings.ToLower(origin)] = struct{}{}
	}

	return func(next http.Handler) http.Handler {
		if len(allowed) == 0 {
			return next
		}

		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			writer.Header().Add("Vary", "Origin")

			grant, granted := grantedOrigin(allowed, request.Header.Get("Origin"))
			if !granted {
				next.ServeHTTP(writer, request)

				return
			}

			writer.Header().Set("Access-Control-Allow-Origin", grant)
			writer.Header().Set("Access-Control-Expose-Headers", corsExposed)

			if !isPreflight(request) {
				next.ServeHTTP(writer, request)

				return
			}

			writer.Header().Set("Access-Control-Allow-Methods", corsAllowMethods)
			writer.Header().Set("Access-Control-Allow-Headers", corsAllowHeaders)
			writer.Header().Set("Access-Control-Max-Age", preflightMaxAge)
			writer.WriteHeader(http.StatusNoContent)
		})
	}
}

func grantedOrigin(allowed map[string]struct{}, origin string) (string, bool) {
	if origin == "" {
		return "", false
	}

	if _, any := allowed[anyOrigin]; any {
		return anyOrigin, true
	}

	if _, listed := allowed[strings.ToLower(origin)]; listed {
		return origin, true
	}

	return "", false
}

func isPreflight(request *http.Request) bool {
	return request.Method == http.MethodOptions && request.Header.Get("Access-Control-Request-Method") != ""
}
