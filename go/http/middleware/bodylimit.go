package middleware

import (
	"net/http"

	"github.com/vinnedev/boilerplates/go/http/helpers"
)

func BodyLimit(maxBytes int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			if request.ContentLength > maxBytes {
				helpers.RespondError(writer, request, http.StatusRequestEntityTooLarge, "request body is too large")

				return
			}

			request.Body = http.MaxBytesReader(serverWriter(writer), request.Body, maxBytes)
			next.ServeHTTP(writer, request)
		})
	}
}

func serverWriter(writer http.ResponseWriter) http.ResponseWriter {
	for {
		wrapper, wrapped := writer.(interface{ Unwrap() http.ResponseWriter })
		if !wrapped {
			return writer
		}

		writer = wrapper.Unwrap()
	}
}
