package config_test

import (
	"errors"
	"log/slog"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/vinnedev/boilerplates/go/http/config"
)

var (
	databaseURL  = connectionURL("localhost:5432")
	readerURL    = connectionURL("replica:5432")
	migrationURL = connectionURL("primary-admin:5432")
)

var keys = []string{
	"ENV_MODE",
	"SERVICE_NAME",
	"APP_VERSION",
	"LOG_LEVEL",
	"HOST",
	"PORT",
	"REQUEST_TIMEOUT",
	"SHUTDOWN_DELAY",
	"GRACEFUL_SHUTDOWN_TIMEOUT",
	"MAX_BODY_BYTES",
	"DATABASE_URL",
	"DATABASE_READER_URL",
	"DATABASE_MIGRATION_URL",
	"DATABASE_MAX_CONNS",
	"DATABASE_MIN_CONNS",
	"DATABASE_CONNECT_TIMEOUT",
	"DATABASE_MAX_CONN_LIFETIME",
	"DATABASE_MAX_CONN_IDLE_TIME",
}

func TestLoad(t *testing.T) {
	defaults := config.Config{
		Environment:     "production",
		ServiceName:     "http-service",
		Version:         "dev",
		LogLevel:        slog.LevelInfo,
		Port:            8080,
		RequestTimeout:  10 * time.Second,
		ShutdownTimeout: 15 * time.Second,
		MaxBodyBytes:    1 << 20,
		Database: config.Database{
			URL:             databaseURL,
			MigrationURL:    databaseURL,
			ApplicationName: "http-service",
			MaxConnections:  10,
			MinConnections:  1,
			ConnectTimeout:  10 * time.Second,
			MaxConnLifetime: 30 * time.Minute,
			MaxConnIdleTime: 5 * time.Minute,
		},
	}

	overridden := config.Config{
		Environment:     "development",
		ServiceName:     "catalog",
		Version:         "1.4.2",
		LogLevel:        slog.LevelDebug,
		Host:            "127.0.0.1",
		Port:            9090,
		RequestTimeout:  3 * time.Second,
		ShutdownDelay:   5 * time.Second,
		ShutdownTimeout: 20 * time.Second,
		MaxBodyBytes:    2048,
		Database: config.Database{
			URL:             databaseURL,
			ReaderURL:       readerURL,
			MigrationURL:    migrationURL,
			ApplicationName: "catalog",
			MaxConnections:  25,
			MinConnections:  5,
			ConnectTimeout:  4 * time.Second,
			MaxConnLifetime: time.Hour,
			MaxConnIdleTime: time.Minute,
		},
	}

	tests := []struct {
		name        string
		environment map[string]string
		want        config.Config
	}{
		{
			name:        "defaults",
			environment: map[string]string{"DATABASE_URL": databaseURL},
			want:        defaults,
		},
		{
			name: "overrides",
			environment: map[string]string{
				"ENV_MODE":                    "development",
				"SERVICE_NAME":                "catalog",
				"APP_VERSION":                 "1.4.2",
				"LOG_LEVEL":                   "DEBUG",
				"HOST":                        "127.0.0.1",
				"PORT":                        "9090",
				"REQUEST_TIMEOUT":             "3s",
				"SHUTDOWN_DELAY":              "5s",
				"GRACEFUL_SHUTDOWN_TIMEOUT":   "20s",
				"MAX_BODY_BYTES":              "2048",
				"DATABASE_URL":                " " + databaseURL + " ",
				"DATABASE_READER_URL":         readerURL,
				"DATABASE_MIGRATION_URL":      migrationURL,
				"DATABASE_MAX_CONNS":          "25",
				"DATABASE_MIN_CONNS":          "5",
				"DATABASE_CONNECT_TIMEOUT":    "4s",
				"DATABASE_MAX_CONN_LIFETIME":  "1h",
				"DATABASE_MAX_CONN_IDLE_TIME": "1m",
			},
			want: overridden,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setEnvironment(t, tt.environment)

			got, err := config.Load()
			if err != nil {
				t.Fatalf("Load() error = %v, want nil", err)
			}

			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("Load() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestLoadRejectsInvalidConfiguration(t *testing.T) {
	tests := []struct {
		name        string
		environment map[string]string
		wantErr     error
		wantKeys    []string
	}{
		{
			name:        "missing_database_url",
			environment: map[string]string{},
			wantErr:     config.ErrRequired,
			wantKeys:    []string{"DATABASE_URL"},
		},
		{
			name:        "port_out_of_range",
			environment: map[string]string{"DATABASE_URL": databaseURL, "PORT": "70000"},
			wantErr:     config.ErrInvalid,
			wantKeys:    []string{"PORT"},
		},
		{
			name:        "port_not_a_number",
			environment: map[string]string{"DATABASE_URL": databaseURL, "PORT": "sensitive-typo"},
			wantErr:     config.ErrInvalid,
			wantKeys:    []string{"PORT"},
		},
		{
			name:        "unknown_log_level",
			environment: map[string]string{"DATABASE_URL": databaseURL, "LOG_LEVEL": "verbose"},
			wantErr:     config.ErrInvalid,
			wantKeys:    []string{"LOG_LEVEL"},
		},
		{
			name:        "pool_minimum_above_maximum",
			environment: map[string]string{"DATABASE_URL": databaseURL, "DATABASE_MAX_CONNS": "2", "DATABASE_MIN_CONNS": "3"},
			wantErr:     config.ErrInvalid,
			wantKeys:    []string{"DATABASE_MIN_CONNS"},
		},
		{
			name:        "host_is_not_an_address",
			environment: map[string]string{"DATABASE_URL": databaseURL, "HOST": "all-interfaces"},
			wantErr:     config.ErrInvalid,
			wantKeys:    []string{"HOST"},
		},
		{
			name:        "shutdown_shorter_than_request",
			environment: map[string]string{"DATABASE_URL": databaseURL, "REQUEST_TIMEOUT": "1m", "GRACEFUL_SHUTDOWN_TIMEOUT": "30s"},
			wantErr:     config.ErrInvalid,
			wantKeys:    []string{"GRACEFUL_SHUTDOWN_TIMEOUT", "REQUEST_TIMEOUT"},
		},
		{
			name: "every_problem_is_reported",
			environment: map[string]string{
				"DATABASE_URL":              databaseURL,
				"REQUEST_TIMEOUT":           "soon",
				"GRACEFUL_SHUTDOWN_TIMEOUT": "10h",
				"MAX_BODY_BYTES":            "unlimited",
			},
			wantErr:  config.ErrInvalid,
			wantKeys: []string{"REQUEST_TIMEOUT", "GRACEFUL_SHUTDOWN_TIMEOUT", "MAX_BODY_BYTES"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setEnvironment(t, tt.environment)

			_, err := config.Load()
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Load() error = %v, want %v", err, tt.wantErr)
			}

			for _, key := range tt.wantKeys {
				if !strings.Contains(err.Error(), key) {
					t.Errorf("Load() error = %q, want it to name %s", err, key)
				}
			}

			for _, value := range tt.environment {
				if strings.Contains(err.Error(), value) {
					t.Errorf("Load() error = %q, want no configured value in it", err)
				}
			}
		})
	}
}

func connectionURL(host string) string {
	address := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword("app", "local-value"),
		Host:     host,
		Path:     "/app",
		RawQuery: "sslmode=disable",
	}

	return address.String()
}

func setEnvironment(t *testing.T, environment map[string]string) {
	t.Helper()

	for _, key := range keys {
		t.Setenv(key, environment[key])
	}
}
