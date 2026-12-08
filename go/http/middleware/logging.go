package middleware

import (
	"crypto/rand"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/vinnedev/boilerplates/go/http/contracts"
	"github.com/vinnedev/boilerplates/go/http/lib"
)

const (
	HeaderRequestID     = "X-Request-ID"
	HeaderCorrelationID = "X-Correlation-ID"
	maxIdentifierLength = 128
	identifierAlphabet  = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_."
)

var quietPaths = map[string]struct{}{
	contracts.LivenessPath:  {},
	contracts.ReadinessPath: {},
}

var quietMethods = map[string]struct{}{
	http.MethodGet:  {},
	http.MethodHead: {},
}

var completionMessages = map[bool]string{
	false: "request completed",
	true:  "request aborted",
}

func LoggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		startedAt := time.Now()
		requestID := identifier(request.Header.Get(HeaderRequestID), rand.Text())
		correlationID := identifier(request.Header.Get(HeaderCorrelationID), requestID)

		writer.Header().Set(HeaderRequestID, requestID)
		writer.Header().Set(HeaderCorrelationID, correlationID)

		ctx := lib.WithRequestContext(request.Context(),
			slog.String("request_id", requestID),
			slog.String("correlation_id", correlationID),
			slog.String("method", request.Method),
			slog.String("path", request.URL.Path),
		)

		recorder := newResponseRecorder(writer)
		aborted := true

		defer func() {
			slog.LogAttrs(ctx, completionLevel(recorder.status, request, aborted), completionMessages[aborted],
				slog.Int("status", recorder.status),
				slog.Int64("response_bytes", recorder.bytes),
				slog.Int64("duration_ms", time.Since(startedAt).Milliseconds()),
			)
		}()

		next.ServeHTTP(recorder, request.WithContext(ctx))

		aborted = false
	})
}

func completionLevel(status int, request *http.Request, aborted bool) slog.Level {
	if aborted {
		return slog.LevelWarn
	}

	if status >= http.StatusInternalServerError {
		return slog.LevelError
	}

	_, probePath := quietPaths[request.URL.Path]
	_, probeMethod := quietMethods[request.Method]

	if probePath && probeMethod && status < http.StatusBadRequest {
		return slog.LevelDebug
	}

	return slog.LevelInfo
}

func identifier(candidate, fallback string) string {
	if candidate == "" || len(candidate) > maxIdentifierLength {
		return fallback
	}

	if strings.Trim(candidate, identifierAlphabet) != "" {
		return fallback
	}

	return candidate
}

type responseRecorder struct {
	http.ResponseWriter

	status      int
	bytes       int64
	wroteHeader bool
}

func newResponseRecorder(writer http.ResponseWriter) *responseRecorder {
	return &responseRecorder{ResponseWriter: writer, status: http.StatusOK}
}

func (recorder *responseRecorder) WriteHeader(status int) {
	if recorder.wroteHeader {
		return
	}

	if isInformational(status) {
		recorder.ResponseWriter.WriteHeader(status)

		return
	}

	recorder.status = status
	recorder.wroteHeader = true
	recorder.ResponseWriter.WriteHeader(status)
}

func (recorder *responseRecorder) Write(body []byte) (int, error) {
	recorder.WriteHeader(http.StatusOK)

	written, err := recorder.ResponseWriter.Write(body)
	recorder.bytes += int64(written)

	return written, err
}

func (recorder *responseRecorder) Unwrap() http.ResponseWriter {
	return recorder.ResponseWriter
}

func isInformational(status int) bool {
	return status >= http.StatusContinue && status < http.StatusOK && status != http.StatusSwitchingProtocols
}
