package middleware

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/vinnedev/boilerplates/go/http/helpers"
)

var abandonedHeaders = []string{
	"Content-Disposition",
	"Content-Encoding",
	"Content-Length",
	"Content-Range",
	"ETag",
	"Last-Modified",
	"Location",
}

func Recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		recorder, ok := writer.(*responseRecorder)
		if !ok {
			recorder = newResponseRecorder(writer)
		}

		defer func() {
			recovered := recover()
			if recovered == nil {
				return
			}

			if isAbort(recovered) {
				panic(http.ErrAbortHandler)
			}

			slog.ErrorContext(request.Context(), "panic recovered",
				slog.String("panic", fmt.Sprint(recovered)),
				slog.String("stack", string(debug.Stack())),
			)

			if recorder.wroteHeader {
				panic(http.ErrAbortHandler)
			}

			for _, name := range abandonedHeaders {
				recorder.Header().Del(name)
			}

			helpers.RespondError(recorder, request, http.StatusInternalServerError, "internal server error")
		}()

		next.ServeHTTP(recorder, request)
	})
}

func isAbort(recovered any) bool {
	failure, ok := recovered.(error)

	return ok && errors.Is(failure, http.ErrAbortHandler)
}
