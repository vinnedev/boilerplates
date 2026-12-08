package health_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/vinnedev/boilerplates/go/http/domain/repositories"
	"github.com/vinnedev/boilerplates/go/http/helpers"
	"github.com/vinnedev/boilerplates/go/http/lib"
	"github.com/vinnedev/boilerplates/go/http/routes"
	"github.com/vinnedev/boilerplates/go/http/services/health"
)

var errUnreachable = errors.New("dial tcp 10.0.0.5:5432: connection refused")

func TestHealthRoutes(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		connected  bool
		draining   bool
		failure    error
		wantStatus int
		wantBody   string
	}{
		{name: "liveness_ignores_dependencies", path: "/live", wantStatus: http.StatusNoContent},
		{
			name:       "ready",
			path:       "/ready",
			connected:  true,
			wantStatus: http.StatusOK,
			wantBody:   `{"ready":true,"database":true,"draining":false}`,
		},
		{
			name:       "not_ready_while_draining",
			path:       "/ready",
			connected:  true,
			draining:   true,
			wantStatus: http.StatusServiceUnavailable,
			wantBody:   `{"ready":false,"database":true,"draining":true}`,
		},
		{name: "liveness_ignores_draining", path: "/live", draining: true, wantStatus: http.StatusNoContent},
		{
			name:       "not_ready_when_database_fails",
			path:       "/ready",
			connected:  true,
			failure:    errUnreachable,
			wantStatus: http.StatusServiceUnavailable,
			wantBody:   `{"ready":false,"database":false,"draining":false}`,
		},
		{
			name:       "not_ready_before_connecting",
			path:       "/ready",
			wantStatus: http.StatusServiceUnavailable,
			wantBody:   `{"ready":false,"database":false,"draining":false}`,
		},
		{name: "v1_health", path: "/api/v1/health", connected: true, wantStatus: http.StatusOK, wantBody: `{"status":"ok"}`},
		{
			name:       "v1_health_hides_cause",
			path:       "/api/v1/health",
			connected:  true,
			failure:    errUnreachable,
			wantStatus: http.StatusServiceUnavailable,
			wantBody:   `{"message":"service unavailable","status":503,"error":"unavailable"}`,
		},
		{
			name:       "health_is_not_published_in_v2",
			path:       "/api/v2/health",
			connected:  true,
			wantStatus: http.StatusNotFound,
			wantBody:   `{"message":"route not found","status":404,"error":"not_found"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.connected {
				lib.UseRepositories(&repositories.Container{Ping: fakePing{failure: tt.failure}})
				t.Cleanup(lib.CloseDatabase)
			}

			serving, stop := context.WithCancel(t.Context())
			defer stop()

			if tt.draining {
				stop()
			}

			recorder := httptest.NewRecorder()
			newHandler(serving).ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.path, nil))

			if recorder.Code != tt.wantStatus {
				t.Errorf("GET %s status = %d, want %d", tt.path, recorder.Code, tt.wantStatus)
			}

			if tt.wantBody == "" {
				if recorder.Body.Len() != 0 {
					t.Errorf("GET %s body = %s, want empty", tt.path, recorder.Body)
				}

				return
			}

			if diff := cmp.Diff(decode(t, tt.wantBody), decode(t, recorder.Body.String())); diff != "" {
				t.Errorf("GET %s body mismatch (-want +got):\n%s", tt.path, diff)
			}
		})
	}
}

func TestCheck(t *testing.T) {
	lib.UseRepositories(&repositories.Container{Ping: fakePing{failure: errUnreachable}})
	t.Cleanup(lib.CloseDatabase)

	if err := health.Check(t.Context()); !errors.Is(err, errUnreachable) {
		t.Errorf("Check() error = %v, want %v", err, errUnreachable)
	}
}

func newHandler(serving context.Context) http.Handler {
	router := lib.NewRouter(
		restError(http.StatusNotFound, "route not found"),
		restError(http.StatusMethodNotAllowed, "method not allowed"),
	)

	health.Probes(serving, router)
	routes.SetupRoutes(router.Group("/api/v1"), router.Group("/api/v2"))

	return router
}

func restError(status int, message string) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		helpers.RespondError(writer, request, status, message)
	}
}

func decode(t *testing.T, body string) any {
	t.Helper()

	var value any

	if err := json.Unmarshal([]byte(body), &value); err != nil {
		t.Fatalf("decode %q: %v", body, err)
	}

	return value
}

type fakePing struct {
	failure error
}

func (fake fakePing) Check(context.Context) error {
	return fake.failure
}
