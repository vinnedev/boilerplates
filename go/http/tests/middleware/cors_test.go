package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/vinnedev/boilerplates/go/http/middleware"
)

func TestCORS(t *testing.T) {
	tests := []struct {
		name            string
		allowed         []string
		method          string
		origin          string
		requestedMethod string
		wantStatus      int
		wantOrigin      string
		wantMethods     bool
		wantVary        string
	}{
		{
			name:       "disabled_without_origins",
			method:     http.MethodGet,
			origin:     "https://app.example.com",
			wantStatus: http.StatusOK,
		},
		{
			name:       "listed_origin",
			allowed:    []string{"https://app.example.com"},
			method:     http.MethodGet,
			origin:     "https://app.example.com",
			wantStatus: http.StatusOK,
			wantOrigin: "https://app.example.com",
			wantVary:   "Origin",
		},
		{
			name:       "unlisted_origin",
			allowed:    []string{"https://app.example.com"},
			method:     http.MethodGet,
			origin:     "https://evil.example.com",
			wantStatus: http.StatusOK,
			wantVary:   "Origin",
		},
		{
			name:       "suffix_lookalike_origin",
			allowed:    []string{"https://app.example.com"},
			method:     http.MethodGet,
			origin:     "https://app.example.com.evil.test",
			wantStatus: http.StatusOK,
			wantVary:   "Origin",
		},
		{
			name:       "request_without_origin",
			allowed:    []string{"https://app.example.com"},
			method:     http.MethodGet,
			wantStatus: http.StatusOK,
			wantVary:   "Origin",
		},
		{
			name:       "wildcard",
			allowed:    []string{"*"},
			method:     http.MethodGet,
			origin:     "https://anything.example.com",
			wantStatus: http.StatusOK,
			wantOrigin: "*",
			wantVary:   "Origin",
		},
		{
			name:            "preflight_from_listed_origin",
			allowed:         []string{"https://app.example.com"},
			method:          http.MethodOptions,
			origin:          "https://app.example.com",
			requestedMethod: http.MethodPost,
			wantStatus:      http.StatusNoContent,
			wantOrigin:      "https://app.example.com",
			wantMethods:     true,
			wantVary:        "Origin",
		},
		{
			name:            "preflight_from_unlisted_origin",
			allowed:         []string{"https://app.example.com"},
			method:          http.MethodOptions,
			origin:          "https://evil.example.com",
			requestedMethod: http.MethodPost,
			wantStatus:      http.StatusOK,
			wantVary:        "Origin",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequestWithContext(t.Context(), tt.method, "/api/v1/items", nil)
			request.Header.Set("Origin", tt.origin)
			request.Header.Set("Access-Control-Request-Method", tt.requestedMethod)

			recorder := httptest.NewRecorder()
			middleware.CORS(tt.allowed)(respond(http.StatusOK, "ok")).ServeHTTP(recorder, request)

			if recorder.Code != tt.wantStatus {
				t.Errorf("CORS(%v) status = %d, want %d", tt.allowed, recorder.Code, tt.wantStatus)
			}

			if got := recorder.Header().Get("Access-Control-Allow-Origin"); got != tt.wantOrigin {
				t.Errorf("CORS(%v) Access-Control-Allow-Origin = %q, want %q", tt.allowed, got, tt.wantOrigin)
			}

			if got := recorder.Header().Get("Access-Control-Allow-Methods") != ""; got != tt.wantMethods {
				t.Errorf("CORS(%v) sent Access-Control-Allow-Methods = %t, want %t", tt.allowed, got, tt.wantMethods)
			}

			if got := recorder.Header().Get("Vary"); got != tt.wantVary {
				t.Errorf("CORS(%v) Vary = %q, want %q", tt.allowed, got, tt.wantVary)
			}

			if got := recorder.Header().Get("Access-Control-Allow-Credentials"); got != "" {
				t.Errorf("CORS(%v) Access-Control-Allow-Credentials = %q, want it absent", tt.allowed, got)
			}
		})
	}
}
