package middleware_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/vinnedev/boilerplates/go/http/config"
	"github.com/vinnedev/boilerplates/go/http/lib"
	"github.com/vinnedev/boilerplates/go/http/middleware"
)

func TestLoggingMiddlewareIdentifiers(t *testing.T) {
	tests := []struct {
		name            string
		requestID       string
		correlationID   string
		wantRequestID   string
		wantCorrelation string
	}{
		{name: "generated_when_absent"},
		{name: "request_id_reused", requestID: "req-42", wantRequestID: "req-42", wantCorrelation: "req-42"},
		{name: "both_reused", requestID: "req-42", correlationID: "order.7_a", wantRequestID: "req-42", wantCorrelation: "order.7_a"},
		{name: "unsafe_request_id_replaced", requestID: "req\n{\"level\":\"ERROR\"}"},
		{name: "oversized_request_id_replaced", requestID: strings.Repeat("a", 129)},
		{name: "unsafe_correlation_falls_back_to_request_id", requestID: "req-42", correlationID: "<script>", wantRequestID: "req-42", wantCorrelation: "req-42"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			captureLogs(t, slog.LevelInfo)

			request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/items", nil)
			request.Header.Set(middleware.HeaderRequestID, tt.requestID)
			request.Header.Set(middleware.HeaderCorrelationID, tt.correlationID)

			recorder := httptest.NewRecorder()
			middleware.LoggingMiddleware(respond(http.StatusOK, "ok")).ServeHTTP(recorder, request)

			requestID := recorder.Header().Get(middleware.HeaderRequestID)
			correlationID := recorder.Header().Get(middleware.HeaderCorrelationID)

			if tt.wantRequestID == "" && (len(requestID) < 20 || requestID == tt.requestID) {
				t.Errorf("LoggingMiddleware() request ID = %q, want a generated identifier", requestID)
			}

			if tt.wantRequestID != "" && requestID != tt.wantRequestID {
				t.Errorf("LoggingMiddleware() request ID = %q, want %q", requestID, tt.wantRequestID)
			}

			if tt.wantCorrelation == "" && correlationID != requestID {
				t.Errorf("LoggingMiddleware() correlation ID = %q, want the request ID %q", correlationID, requestID)
			}

			if tt.wantCorrelation != "" && correlationID != tt.wantCorrelation {
				t.Errorf("LoggingMiddleware() correlation ID = %q, want %q", correlationID, tt.wantCorrelation)
			}
		})
	}
}

func TestLoggingMiddlewareRecord(t *testing.T) {
	tests := []struct {
		name      string
		method    string
		path      string
		status    int
		level     slog.Level
		wantLevel string
	}{
		{name: "success_is_info", method: http.MethodPost, path: "/api/v1/items", status: http.StatusOK, level: slog.LevelInfo, wantLevel: "INFO"},
		{name: "client_error_is_info", method: http.MethodPost, path: "/api/v1/items", status: http.StatusNotFound, level: slog.LevelInfo, wantLevel: "INFO"},
		{name: "server_error_is_error", method: http.MethodPost, path: "/api/v1/items", status: http.StatusBadGateway, level: slog.LevelInfo, wantLevel: "ERROR"},
		{name: "probe_is_silent_at_info", method: http.MethodGet, path: "/ready", status: http.StatusOK, level: slog.LevelInfo},
		{name: "probe_is_debug", method: http.MethodGet, path: "/live", status: http.StatusOK, level: slog.LevelDebug, wantLevel: "DEBUG"},
		{name: "failing_probe_is_error", method: http.MethodGet, path: "/ready", status: http.StatusServiceUnavailable, level: slog.LevelInfo, wantLevel: "ERROR"},
		{name: "other_method_on_probe_path_is_info", method: http.MethodPost, path: "/ready", status: http.StatusOK, level: slog.LevelInfo, wantLevel: "INFO"},
		{name: "rejected_probe_request_is_info", method: http.MethodGet, path: "/live", status: http.StatusMethodNotAllowed, level: slog.LevelInfo, wantLevel: "INFO"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logs := captureLogs(t, tt.level)

			request := httptest.NewRequestWithContext(t.Context(), tt.method, tt.path+"?token=query-secret", strings.NewReader("body-secret"))
			request.Header.Set(middleware.HeaderRequestID, "req-42")
			request.Header.Set("Authorization", "Bearer header-secret")

			middleware.LoggingMiddleware(respond(tt.status, "four")).ServeHTTP(httptest.NewRecorder(), request)

			for _, secret := range []string{"query-secret", "body-secret", "header-secret"} {
				if strings.Contains(logs.String(), secret) {
					t.Errorf("LoggingMiddleware() logs = %s, want no %q", logs, secret)
				}
			}

			if tt.wantLevel == "" {
				if logs.Len() != 0 {
					t.Errorf("LoggingMiddleware() logs = %s, want none", logs)
				}

				return
			}

			want := map[string]any{
				"level":          tt.wantLevel,
				"msg":            "request completed",
				"request_id":     "req-42",
				"correlation_id": "req-42",
				"method":         tt.method,
				"path":           tt.path,
				"status":         float64(tt.status),
				"response_bytes": float64(4),
			}

			got := decodeRecord(t, logs)
			delete(got, "time")
			delete(got, "duration_ms")
			delete(got, "service")
			delete(got, "environment")
			delete(got, "version")

			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("LoggingMiddleware() record mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestLoggingMiddlewareInformationalStatus(t *testing.T) {
	logs := captureLogs(t, slog.LevelInfo)

	handler := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Link", "</style.css>; rel=preload")
		writer.WriteHeader(http.StatusEarlyHints)
		writer.WriteHeader(http.StatusCreated)
	})

	server := httptest.NewServer(middleware.LoggingMiddleware(handler))
	defer server.Close()

	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL+"/api/v1/items", nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}

	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatalf("POST after an informational response: %v", err)
	}

	if err := response.Body.Close(); err != nil {
		t.Fatalf("close response: %v", err)
	}

	if response.StatusCode != http.StatusCreated {
		t.Errorf("LoggingMiddleware() status after an informational response = %d, want %d", response.StatusCode, http.StatusCreated)
	}

	server.Close()

	if got := decodeRecord(t, logs)["status"]; got != float64(http.StatusCreated) {
		t.Errorf("LoggingMiddleware() logged status = %v, want %d", got, http.StatusCreated)
	}
}

func TestLoggingMiddlewareRecordsAbortedRequests(t *testing.T) {
	logs := captureLogs(t, slog.LevelInfo)

	aborting := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	})

	func() {
		defer func() {
			if recovered := recover(); recovered == nil {
				t.Error("LoggingMiddleware() swallowed the abort, want it propagated to the server")
			}
		}()

		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/items", nil)
		middleware.Chain(aborting, middleware.LoggingMiddleware, middleware.Recover).ServeHTTP(httptest.NewRecorder(), request)
	}()

	got := decodeRecord(t, logs)
	want := map[string]any{"level": "WARN", "msg": "request aborted", "path": "/api/v1/items"}

	for key, value := range want {
		if got[key] != value {
			t.Errorf("LoggingMiddleware() record %s = %v, want %v", key, got[key], value)
		}
	}
}

func captureLogs(t *testing.T, level slog.Level) *bytes.Buffer {
	t.Helper()

	previous := slog.Default()
	logs := &bytes.Buffer{}

	slog.SetDefault(lib.NewLogger(logs, config.Config{Environment: "production", LogLevel: level}))
	t.Cleanup(func() { slog.SetDefault(previous) })

	return logs
}

func decodeRecord(t *testing.T, logs *bytes.Buffer) map[string]any {
	t.Helper()

	var record map[string]any

	if err := json.Unmarshal(logs.Bytes(), &record); err != nil {
		t.Fatalf("logs = %q, want one JSON record: %v", logs.String(), err)
	}

	return record
}

func respond(status int, body string) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(status)
		_, _ = io.WriteString(writer, body)
	})
}
