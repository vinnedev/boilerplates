package cmd_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/vinnedev/boilerplates/go/http/tests/testdatabase"
	"github.com/vinnedev/boilerplates/go/http/tests/testserver"
)

const (
	requestID = "entry-point-check-42"
	notFound  = `{"message":"route not found","status":404,"error":"not_found"}`
)

func TestServerEntryPoint(t *testing.T) {
	server := testserver.Start(t, testserver.Build(t), map[string]string{
		"DATABASE_URL": testdatabase.Start(t),
		"SERVICE_NAME": "catalog",
		"APP_VERSION":  "1.4.2",
	})

	tests := []struct {
		name         string
		method       string
		path         string
		wantStatus   int
		wantBody     string
		wantLocation string
		wantAllow    string
	}{
		{name: "root_redirects_to_default_version", method: http.MethodGet, path: "/", wantStatus: http.StatusTemporaryRedirect, wantLocation: "/api/v1/"},
		{name: "v1_without_trailing_slash", method: http.MethodGet, path: "/api/v1", wantStatus: http.StatusTemporaryRedirect, wantLocation: "/api/v1/"},
		{name: "v2_without_trailing_slash", method: http.MethodGet, path: "/api/v2", wantStatus: http.StatusTemporaryRedirect, wantLocation: "/api/v2/"},
		{name: "v1_root", method: http.MethodGet, path: "/api/v1/", wantStatus: http.StatusOK, wantBody: `{"service":"catalog","version":"1.4.2","api":"v1"}`},
		{name: "v2_root", method: http.MethodGet, path: "/api/v2/", wantStatus: http.StatusOK, wantBody: `{"service":"catalog","version":"1.4.2","api":"v2"}`},
		{name: "missing_version", method: http.MethodGet, path: "/api/v3/", wantStatus: http.StatusNotFound, wantBody: notFound},
		{name: "unknown_path", method: http.MethodGet, path: "/metrics", wantStatus: http.StatusNotFound, wantBody: notFound},
		{name: "known_resource", method: http.MethodGet, path: "/api/v1/items", wantStatus: http.StatusOK, wantBody: `{"items":[]}`},
		{name: "known_resource_v2", method: http.MethodGet, path: "/api/v2/items", wantStatus: http.StatusOK, wantBody: `{"data":[],"page":{"next_after":null}}`},
		{name: "v1_health", method: http.MethodGet, path: "/api/v1/health", wantStatus: http.StatusOK, wantBody: `{"status":"ok"}`},
		{name: "health_is_v1_only", method: http.MethodGet, path: "/api/v2/health", wantStatus: http.StatusNotFound, wantBody: notFound},
		{name: "liveness", method: http.MethodGet, path: "/live", wantStatus: http.StatusNoContent},
		{name: "readiness", method: http.MethodGet, path: "/ready", wantStatus: http.StatusOK, wantBody: `{"ready":true,"database":true,"draining":false}`},
		{
			name:       "unsupported_method",
			method:     http.MethodPut,
			path:       "/api/v1/",
			wantStatus: http.StatusMethodNotAllowed,
			wantBody:   `{"message":"method not allowed","status":405,"error":"method_not_allowed"}`,
			wantAllow:  "GET, HEAD",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := server.Request(t, tt.method, tt.path, "", http.Header{"X-Request-Id": {requestID}})

			if response.Status != tt.wantStatus {
				t.Errorf("%s %s status = %d, want %d", tt.method, tt.path, response.Status, tt.wantStatus)
			}

			if got := response.Header.Get("Location"); got != tt.wantLocation {
				t.Errorf("%s %s Location = %q, want %q", tt.method, tt.path, got, tt.wantLocation)
			}

			if got := response.Header.Get("Allow"); got != tt.wantAllow {
				t.Errorf("%s %s Allow = %q, want %q", tt.method, tt.path, got, tt.wantAllow)
			}

			if got := response.Header.Get("X-Request-Id"); got != requestID {
				t.Errorf("%s %s X-Request-ID = %q, want %q", tt.method, tt.path, got, requestID)
			}

			if got := response.Header.Get("X-Content-Type-Options"); got != "nosniff" {
				t.Errorf("%s %s X-Content-Type-Options = %q, want %q", tt.method, tt.path, got, "nosniff")
			}

			if tt.wantBody == "" {
				return
			}

			if diff := cmp.Diff(decode(t, tt.wantBody), decode(t, response.Body)); diff != "" {
				t.Errorf("%s %s body mismatch (-want +got):\n%s", tt.method, tt.path, diff)
			}
		})
	}

	t.Run("graceful_stop_on_sigterm", func(t *testing.T) {
		if err := server.Stop(t); err != nil {
			t.Errorf("service exit after SIGTERM = %v, want a clean exit\n%s", err, server.Logs())
		}

		logs := server.Logs()

		for _, fragment := range []string{"service started", "request completed", requestID, "shutdown started", "service stopped"} {
			if !strings.Contains(logs, fragment) {
				t.Errorf("service logs miss %q:\n%s", fragment, logs)
			}
		}

		if strings.Contains(logs, testdatabase.Password) {
			t.Errorf("service logs contain the database password:\n%s", logs)
		}

		if strings.Contains(logs, `"path":"/live"`) {
			t.Errorf("service logs contain successful probe requests at info level:\n%s", logs)
		}
	})
}

func TestServerDrainsBeforeClosing(t *testing.T) {
	const draining = `{"ready":false,"database":true,"draining":true}`

	server := testserver.Start(t, testserver.Build(t), map[string]string{
		"DATABASE_URL":   testdatabase.Start(t),
		"SHUTDOWN_DELAY": "3s",
	})

	server.Terminate(t)

	deadline := time.Now().Add(2 * time.Second)
	readiness := server.Request(t, http.MethodGet, "/ready", "", nil)

	for readiness.Status != http.StatusServiceUnavailable && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)

		readiness = server.Request(t, http.MethodGet, "/ready", "", nil)
	}

	if readiness.Status != http.StatusServiceUnavailable {
		t.Errorf("GET /ready after SIGTERM status = %d, want %d", readiness.Status, http.StatusServiceUnavailable)
	}

	if diff := cmp.Diff(decode(t, draining), decode(t, readiness.Body)); diff != "" {
		t.Errorf("GET /ready after SIGTERM body mismatch (-want +got):\n%s", diff)
	}

	if response := server.Request(t, http.MethodGet, "/api/v1/items", "", nil); response.Status != http.StatusOK {
		t.Errorf("GET /api/v1/items while draining status = %d, want %d", response.Status, http.StatusOK)
	}

	if err := server.Wait(t); err != nil {
		t.Errorf("service exit after draining = %v, want a clean exit\n%s", err, server.Logs())
	}
}

func TestCommands(t *testing.T) {
	binary := testserver.Build(t)
	database := map[string]string{"DATABASE_URL": testdatabase.StartEmpty(t)}
	malformed := map[string]string{"DATABASE_URL": "host=127.0.0.1 user=app password = " + testdatabase.Password + " sslmode=verify_full"}
	implicit := map[string]string{"DATABASE_URL": strings.Replace(database["DATABASE_URL"], "sslmode=disable", "application_name=check", 1)}
	separateRole := map[string]string{
		"DATABASE_URL":             "postgres://app:" + testdatabase.Password + "@127.0.0.1:1/app?sslmode=disable",
		"DATABASE_MIGRATION_URL":   database["DATABASE_URL"],
		"DATABASE_CONNECT_TIMEOUT": "1s",
	}
	unreachable := map[string]string{
		"DATABASE_URL":             "postgres://app:" + testdatabase.Password + "@127.0.0.1:1/app?sslmode=disable",
		"DATABASE_CONNECT_TIMEOUT": "1s",
	}

	steps := []struct {
		name        string
		environment map[string]string
		arguments   []string
		wantFailure bool
		wantOutput  string
	}{
		{name: "migrate_empty_database", environment: database, arguments: []string{"migrate"}, wantOutput: "migrations applied"},
		{name: "migrate_is_repeatable", environment: database, arguments: []string{"migrate"}, wantOutput: "migrations applied"},
		{name: "rollback_latest", environment: database, arguments: []string{"rollback"}, wantOutput: "0001_create_items"},
		{name: "rollback_with_nothing_applied", environment: database, arguments: []string{"rollback"}, wantOutput: "no migration to revert"},
		{name: "migrate_after_rollback", environment: database, arguments: []string{"migrate"}, wantOutput: "migrations applied"},
		{name: "unknown_command", environment: database, arguments: []string{"destroy"}, wantFailure: true, wantOutput: "unknown command"},
		{name: "missing_database_url", environment: map[string]string{}, arguments: []string{"serve"}, wantFailure: true, wantOutput: "DATABASE_URL: required"},
		{name: "invalid_port", environment: map[string]string{"DATABASE_URL": database["DATABASE_URL"], "PORT": "http"}, arguments: []string{"serve"}, wantFailure: true, wantOutput: "PORT: invalid value"},
		{name: "invalid_log_level", environment: map[string]string{"DATABASE_URL": database["DATABASE_URL"], "LOG_LEVEL": "verbose"}, arguments: []string{"serve"}, wantFailure: true, wantOutput: "LOG_LEVEL: invalid value"},
		{name: "invalid_duration", environment: map[string]string{"DATABASE_URL": database["DATABASE_URL"], "REQUEST_TIMEOUT": "fast"}, arguments: []string{"migrate"}, wantFailure: true, wantOutput: "REQUEST_TIMEOUT: invalid value"},
		{name: "malformed_database_url", environment: malformed, arguments: []string{"migrate"}, wantFailure: true, wantOutput: "database url cannot be parsed"},
		{name: "database_url_without_sslmode", environment: implicit, arguments: []string{"serve"}, wantFailure: true, wantOutput: "must set sslmode"},
		{name: "migrate_with_its_own_url", environment: separateRole, arguments: []string{"migrate"}, wantOutput: "migrations applied"},
		{name: "unreachable_database", environment: unreachable, arguments: []string{"serve"}, wantFailure: true, wantOutput: "ping database"},
	}

	for _, step := range steps {
		t.Run(step.name, func(t *testing.T) {
			output, err := testserver.Run(t, binary, step.environment, step.arguments...)

			if failed := err != nil; failed != step.wantFailure {
				t.Errorf("service %v failed = %t (%v), want %t\n%s", step.arguments, failed, err, step.wantFailure, output)
			}

			if !strings.Contains(output, step.wantOutput) {
				t.Errorf("service %v output = %q, want it to contain %q", step.arguments, output, step.wantOutput)
			}

			if strings.Contains(output, testdatabase.Password) {
				t.Errorf("service %v output = %q, want no database password", step.arguments, output)
			}
		})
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
