package middleware_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/vinnedev/boilerplates/go/http/helpers"
	"github.com/vinnedev/boilerplates/go/http/middleware"
)

func TestSecurityHeaders(t *testing.T) {
	recorder := httptest.NewRecorder()
	middleware.SecurityHeaders(respond(http.StatusOK, "ok")).ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))

	want := map[string]string{
		"Cache-Control":           "no-store",
		"Content-Security-Policy": "default-src 'none'; frame-ancestors 'none'",
		"Referrer-Policy":         "no-referrer",
		"X-Content-Type-Options":  "nosniff",
		"X-Frame-Options":         "DENY",
	}

	got := make(map[string]string, len(want))
	for name := range want {
		got[name] = recorder.Header().Get(name)
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("SecurityHeaders() mismatch (-want +got):\n%s", diff)
	}
}

func TestTimeout(t *testing.T) {
	var remaining time.Duration

	handler := middleware.Timeout(time.Minute)(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		deadline, _ := request.Context().Deadline()
		remaining = time.Until(deadline)
	}))

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))

	if remaining <= 0 || remaining > time.Minute {
		t.Errorf("Timeout(1m) left %s on the request context, want a deadline within one minute", remaining)
	}
}

func TestTimeoutExpires(t *testing.T) {
	var cause error

	handler := middleware.Timeout(time.Millisecond)(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		<-request.Context().Done()
		cause = request.Context().Err()
	}))

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))

	if !errors.Is(cause, context.DeadlineExceeded) {
		t.Errorf("Timeout(1ms) context error = %v, want %v", cause, context.DeadlineExceeded)
	}
}

func TestBodyLimit(t *testing.T) {
	tests := []struct {
		name          string
		body          string
		hideLength    bool
		wantStatus    int
		wantHandlerOK bool
	}{
		{name: "within_limit", body: `{"name":"mug"}`, wantStatus: http.StatusNoContent, wantHandlerOK: true},
		{name: "declared_length_above_limit", body: `{"name":"` + strings.Repeat("a", 64) + `"}`, wantStatus: http.StatusRequestEntityTooLarge},
		{name: "streamed_body_above_limit", body: `{"name":"` + strings.Repeat("a", 64) + `"}`, hideLength: true, wantStatus: http.StatusRequestEntityTooLarge},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reached := false

			handler := middleware.BodyLimit(32)(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				reached = true

				var decoded struct {
					Name string `json:"name"`
				}

				if err := helpers.DecodeJSON(request, &decoded); err != nil {
					helpers.RespondFailure(writer, request, err)

					return
				}

				writer.WriteHeader(http.StatusNoContent)
			}))

			request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(tt.body))
			request.Header.Set("Content-Type", "application/json")

			if tt.hideLength {
				request.ContentLength = -1
			}

			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)

			if recorder.Code != tt.wantStatus {
				t.Errorf("BodyLimit(32) status = %d, want %d", recorder.Code, tt.wantStatus)
			}

			if !tt.hideLength && reached != tt.wantHandlerOK {
				t.Errorf("BodyLimit(32) reached handler = %t, want %t", reached, tt.wantHandlerOK)
			}
		})
	}
}

func TestBodyLimitClosesConnectionOfOversizedStream(t *testing.T) {
	captureLogs(t, slog.LevelInfo)

	decoding := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var decoded struct {
			Name string `json:"name"`
		}

		helpers.RespondFailure(writer, request, helpers.DecodeJSON(request, &decoded))
	})

	server := httptest.NewServer(middleware.Chain(decoding, middleware.LoggingMiddleware, middleware.BodyLimit(32)))
	defer server.Close()

	body := io.MultiReader(strings.NewReader(`{"name":"` + strings.Repeat("a", 4096) + `"}`))

	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL, body)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}

	request.Header.Set("Content-Type", "application/json")

	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatalf("POST oversized stream: %v", err)
	}

	if err := response.Body.Close(); err != nil {
		t.Fatalf("close response: %v", err)
	}

	if response.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("BodyLimit(32) status = %d, want %d", response.StatusCode, http.StatusRequestEntityTooLarge)
	}

	if !response.Close {
		t.Error("BodyLimit(32) kept the connection open, want the server to close it instead of reading the rest of the body")
	}
}

func TestChainOrder(t *testing.T) {
	var order []string

	mark := func(label string) func(http.Handler) http.Handler {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				order = append(order, label)

				next.ServeHTTP(writer, request)
			})
		}
	}

	handler := middleware.Chain(respond(http.StatusOK, "ok"), mark("first"), mark("second"), mark("third"))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))

	if diff := cmp.Diff([]string{"first", "second", "third"}, order); diff != "" {
		t.Errorf("Chain() order mismatch (-want +got):\n%s", diff)
	}
}
