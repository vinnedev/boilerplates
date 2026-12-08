package middleware_test

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/vinnedev/boilerplates/go/http/helpers"
	"github.com/vinnedev/boilerplates/go/http/middleware"
)

func TestRecover(t *testing.T) {
	logs := captureLogs(t, slog.LevelInfo)

	panicking := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Location", "/api/v1/items/7")
		writer.Header().Set("ETag", `"draft"`)

		panic("index out of range in pricing table")
	})

	handler := middleware.Chain(panicking, middleware.LoggingMiddleware, middleware.Recover)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/items/7", nil))

	if recorder.Code != http.StatusInternalServerError {
		t.Errorf("Recover() status = %d, want %d", recorder.Code, http.StatusInternalServerError)
	}

	requestID := recorder.Header().Get(middleware.HeaderRequestID)
	if requestID == "" {
		t.Error("Recover() response has no X-Request-ID, want the identifier of the failed request")
	}

	for _, name := range []string{"Location", "ETag"} {
		if got := recorder.Header().Get(name); got != "" {
			t.Errorf("Recover() %s = %q, want the header of the abandoned response removed", name, got)
		}
	}

	var got helpers.RestError

	if err := json.Unmarshal(recorder.Body.Bytes(), &got); err != nil {
		t.Fatalf("Recover() body = %s, want a JSON error: %v", recorder.Body, err)
	}

	want := helpers.RestError{Message: "internal server error", Status: http.StatusInternalServerError, Error: "internal_error"}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Recover() body mismatch (-want +got):\n%s", diff)
	}

	if strings.Contains(recorder.Body.String(), "pricing table") {
		t.Errorf("Recover() body = %s, want no panic detail", recorder.Body)
	}

	for _, fragment := range []string{"panic recovered", "pricing table", requestID, `"status":500`} {
		if !strings.Contains(logs.String(), fragment) {
			t.Errorf("Recover() logs = %s, want %q", logs, fragment)
		}
	}
}

func TestRecoverAbortsStartedResponses(t *testing.T) {
	captureLogs(t, slog.LevelInfo)

	tests := []struct {
		name    string
		handler http.HandlerFunc
	}{
		{
			name: "panic_after_first_byte",
			handler: func(writer http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(writer, "partial")

				panic("late failure")
			},
		},
		{
			name: "abort_requested_by_handler",
			handler: func(http.ResponseWriter, *http.Request) {
				panic(http.ErrAbortHandler)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				recovered, _ := recover().(error)
				if !errors.Is(recovered, http.ErrAbortHandler) {
					t.Errorf("Recover() propagated %v, want %v", recovered, http.ErrAbortHandler)
				}
			}()

			middleware.Recover(tt.handler).ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
		})
	}
}
