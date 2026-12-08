package main

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
)

type fakeProbe struct{ err error }

func (f fakeProbe) Ping(context.Context) error { return f.err }

type fakeSubscriber struct{ fakeProbe }

func (fakeSubscriber) Subscribe(context.Context, chan<- broker.Delivery) error { return nil }

func (fakeSubscriber) Close() error { return nil }

type fakePushSubscriber struct{ fakeSubscriber }

func (fakePushSubscriber) Path() string { return "/internal/events" }

func (fakePushSubscriber) ServeHTTP(writer http.ResponseWriter, _ *http.Request) {
	writer.WriteHeader(http.StatusAccepted)
}

func testSettings(enabled bool) settings {
	return settings{Service: "orders-worker", Driver: "queue", HTTPPort: 8080, WorkerEnabled: enabled, ShutdownGrace: time.Second}
}

func TestReadiness(t *testing.T) {
	errDown := errors.New("unreachable")

	tests := []struct {
		name       string
		enabled    bool
		database   error
		broker     error
		wantStatus int
		want       readiness
	}{
		{
			name:       "ready",
			enabled:    true,
			wantStatus: http.StatusOK,
			want:       readiness{Service: "orders-worker", Ready: true, Mode: "active", Transport: "queue", Database: true, Broker: true},
		},
		{
			name:       "standby",
			wantStatus: http.StatusOK,
			want:       readiness{Service: "orders-worker", Ready: true, Mode: "standby", Transport: "queue", Database: true, Broker: true},
		},
		{
			name:       "database_down",
			enabled:    true,
			database:   errDown,
			wantStatus: http.StatusServiceUnavailable,
			want:       readiness{Service: "orders-worker", Mode: "active", Transport: "queue", Broker: true},
		},
		{
			name:       "broker_down",
			enabled:    true,
			broker:     errDown,
			wantStatus: http.StatusServiceUnavailable,
			want:       readiness{Service: "orders-worker", Mode: "active", Transport: "queue", Database: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			source := fakeSubscriber{fakeProbe{err: tt.broker}}
			server := newServer(testSettings(tt.enabled), fakeProbe{err: tt.database}, source)

			recorder := httptest.NewRecorder()
			server.Handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, readinessPath, nil))

			if recorder.Code != tt.wantStatus {
				t.Errorf("GET %s status = %d, want %d", readinessPath, recorder.Code, tt.wantStatus)
			}

			var got readiness

			if err := json.NewDecoder(recorder.Body).Decode(&got); err != nil {
				t.Fatalf("decode readiness: %v", err)
			}

			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("GET %s body mismatch (-want +got):\n%s", readinessPath, diff)
			}
		})
	}
}

func TestRoutes(t *testing.T) {
	tests := []struct {
		name       string
		source     subscriber
		method     string
		path       string
		wantStatus int
	}{
		{name: "liveness", source: fakeSubscriber{}, method: http.MethodGet, path: livenessPath, wantStatus: http.StatusNoContent},
		{name: "liveness_rejects_post", source: fakeSubscriber{}, method: http.MethodPost, path: livenessPath, wantStatus: http.StatusMethodNotAllowed},
		{name: "unknown_path", source: fakeSubscriber{}, method: http.MethodGet, path: "/debug/vars", wantStatus: http.StatusNotFound},
		{name: "push_route_absent_for_pull_driver", source: fakeSubscriber{}, method: http.MethodPost, path: "/internal/events", wantStatus: http.StatusNotFound},
		{name: "push_route_mounted_for_push_driver", source: fakePushSubscriber{}, method: http.MethodPost, path: "/internal/events", wantStatus: http.StatusAccepted},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newServer(testSettings(true), fakeProbe{}, tt.source)

			recorder := httptest.NewRecorder()
			server.Handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), tt.method, tt.path, nil))

			if recorder.Code != tt.wantStatus {
				t.Errorf("%s %s status = %d, want %d", tt.method, tt.path, recorder.Code, tt.wantStatus)
			}
		})
	}
}

func TestNewSubscriberRejectsUnknownDriver(t *testing.T) {
	if _, err := newSubscriber(t.Context(), "carrier-pigeon", nil); err == nil {
		t.Error("newSubscriber() with an unknown driver = nil, want an error")
	}
}

func TestRunRejectsUnknownCommand(t *testing.T) {
	t.Chdir(t.TempDir())

	if err := run([]string{"deploy"}); err == nil {
		t.Error("run() with an unknown command = nil, want an error")
	}
}

func TestRunRejectsUnknownLogLevel(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("LOG_LEVEL", "verbose")

	if err := run(nil); !errors.Is(err, errInvalidSettings) {
		t.Errorf("run() with LOG_LEVEL=verbose error = %v, want %v", err, errInvalidSettings)
	}
}

func TestLoadSettings(t *testing.T) {
	registered := slices.Sorted(maps.Keys(drivers))[0]

	t.Setenv("HTTP_PORT", "9090")
	t.Setenv("WORKER_ENABLED", "false")
	t.Setenv("BROKER_DRIVER", registered)
	t.Setenv("SERVICE_NAME", "orders-worker")

	got, err := loadSettings()
	if err != nil {
		t.Fatalf("loadSettings() error = %v, want nil", err)
	}

	want := settings{Service: "orders-worker", Driver: registered, HTTPPort: 9090}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("loadSettings() mismatch (-want +got):\n%s", diff)
	}

	invalid := map[string]string{
		"BROKER_DRIVER": "carrier-pigeon",
		"HTTP_PORT":     "70000",
	}

	for name, value := range invalid {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, value)

			if _, err := loadSettings(); !errors.Is(err, errInvalidSettings) {
				t.Errorf("loadSettings() with %s=%s error = %v, want %v", name, value, err, errInvalidSettings)
			}
		})
	}
}

type countingProbe struct {
	calls atomic.Int64
}

func (p *countingProbe) Ping(context.Context) error {
	p.calls.Add(1)

	return nil
}

func TestReadinessProbesAreShared(t *testing.T) {
	database := &countingProbe{}
	server := newServer(testSettings(true), database, fakeSubscriber{})

	for range 50 {
		recorder := httptest.NewRecorder()
		server.Handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, readinessPath, nil))

		if recorder.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want %d", readinessPath, recorder.Code, http.StatusOK)
		}
	}

	if got := database.calls.Load(); got != 1 {
		t.Errorf("database pings for 50 requests = %d, want 1", got)
	}
}
