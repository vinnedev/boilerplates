package middleware

import (
	"context"
	"net/http"
	"strings"
	"time"
	"unicode"

	"example.com/microservice/lib"
	"github.com/google/uuid"
)

type requestMetadataKey uint8

const (
	requestIDKey requestMetadataKey = iota
	correlationIDKey
)

func LoggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requestID := identifier(request.Header.Get("X-Request-ID"))
		correlationID := identifier(request.Header.Get("X-Correlation-ID"))
		if request.Header.Get("X-Correlation-ID") == "" {
			correlationID = requestID
		}

		writer.Header().Set("X-Request-ID", requestID)
		writer.Header().Set("X-Correlation-ID", correlationID)
		startedAt := time.Now()
		recorder := &responseRecorder{ResponseWriter: writer, status: http.StatusOK}
		contextWithMetadata := context.WithValue(request.Context(), requestIDKey, requestID)
		contextWithMetadata = context.WithValue(contextWithMetadata, correlationIDKey, correlationID)
		request = request.WithContext(contextWithMetadata)

		next.ServeHTTP(recorder, request)

		logger := lib.WithRequestContext(requestID, correlationID, request.Method, request.URL.Path)
		event := logger.Info()
		if recorder.status >= http.StatusInternalServerError {
			event = logger.Error()
		}

		event.
			Int("status", recorder.status).
			Int64("response_bytes", recorder.bytes).
			Int64("duration_ms", time.Since(startedAt).Milliseconds()).
			Msg("request completed")
	})
}

func RequestID(request *http.Request) string {
	value, _ := request.Context().Value(requestIDKey).(string)
	return value
}

func CorrelationID(request *http.Request) string {
	value, _ := request.Context().Value(correlationIDKey).(string)
	return value
}

func identifier(raw string) string {
	candidate := strings.TrimSpace(raw)
	if candidate == "" || len(candidate) > 128 {
		return uuid.NewString()
	}

	for _, character := range candidate {
		if unicode.IsLetter(character) || unicode.IsDigit(character) || character == '-' || character == '_' || character == '.' {
			continue
		}

		return uuid.NewString()
	}

	return candidate
}

type responseRecorder struct {
	http.ResponseWriter
	status      int
	bytes       int64
	wroteHeader bool
}

func (recorder *responseRecorder) WriteHeader(status int) {
	if recorder.wroteHeader {
		return
	}

	recorder.status = status
	recorder.wroteHeader = true
	recorder.ResponseWriter.WriteHeader(status)
}

func (recorder *responseRecorder) Write(body []byte) (int, error) {
	if !recorder.wroteHeader {
		recorder.WriteHeader(http.StatusOK)
	}

	written, err := recorder.ResponseWriter.Write(body)
	recorder.bytes += int64(written)

	return written, err
}

func (recorder *responseRecorder) Unwrap() http.ResponseWriter {
	return recorder.ResponseWriter
}
