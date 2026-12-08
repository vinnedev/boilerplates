package cmd_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/vinnedev/boilerplates/go/http/tests/testdatabase"
	"github.com/vinnedev/boilerplates/go/http/tests/testserver"
)

const allowedOrigin = "https://app.example.com"

func TestServerAnswersCrossOriginCallers(t *testing.T) {
	server := testserver.Start(t, testserver.Build(t), map[string]string{
		"DATABASE_URL":    testdatabase.Start(t),
		"ALLOWED_ORIGINS": allowedOrigin + ", https://admin.example.com",
	})

	tests := []struct {
		name       string
		method     string
		origin     string
		wantStatus int
		wantOrigin string
	}{
		{name: "preflight_from_listed_origin", method: http.MethodOptions, origin: allowedOrigin, wantStatus: http.StatusNoContent, wantOrigin: allowedOrigin},
		{name: "request_from_listed_origin", method: http.MethodGet, origin: allowedOrigin, wantStatus: http.StatusOK, wantOrigin: allowedOrigin},
		{name: "request_from_unlisted_origin", method: http.MethodGet, origin: "https://evil.example.com", wantStatus: http.StatusOK},
		{name: "preflight_from_unlisted_origin", method: http.MethodOptions, origin: "https://evil.example.com", wantStatus: http.StatusMethodNotAllowed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := server.Request(t, tt.method, "/api/v1/items", "", http.Header{
				"Origin":                        {tt.origin},
				"Access-Control-Request-Method": {http.MethodPost},
			})

			if response.Status != tt.wantStatus {
				t.Errorf("%s /api/v1/items from %s status = %d, want %d", tt.method, tt.origin, response.Status, tt.wantStatus)
			}

			if got := response.Header.Get("Access-Control-Allow-Origin"); got != tt.wantOrigin {
				t.Errorf("%s /api/v1/items from %s Access-Control-Allow-Origin = %q, want %q", tt.method, tt.origin, got, tt.wantOrigin)
			}
		})
	}
}

func TestServerRejectsMalformedOrigins(t *testing.T) {
	output, err := testserver.Run(t, testserver.Build(t), map[string]string{
		"DATABASE_URL":    testdatabase.StartEmpty(t),
		"ALLOWED_ORIGINS": "app.example.com",
	}, "serve")
	if err == nil {
		t.Errorf("service with a malformed origin started, want a startup failure\n%s", output)
	}

	if !strings.Contains(output, "ALLOWED_ORIGINS: invalid value") {
		t.Errorf("service output = %q, want it to name ALLOWED_ORIGINS", output)
	}
}
