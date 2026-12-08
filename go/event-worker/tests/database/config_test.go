package database_test

import (
	"errors"
	"testing"
	"time"

	"github.com/vinnedev/boilerplates/go/event-worker/database"
)

func TestConfigValidate(t *testing.T) {
	valid := database.Config{URL: "postgres://localhost/app?sslmode=verify-full", MaxConnections: 10, MinConnections: 1, ConnectTimeout: time.Second}

	tests := []struct {
		name    string
		mutate  func(*database.Config)
		wantErr error
	}{
		{name: "valid", mutate: func(*database.Config) {}},
		{name: "missing_url", mutate: func(c *database.Config) { c.URL = "" }, wantErr: database.ErrMissingURL},
		{name: "malformed_url", mutate: func(c *database.Config) { c.URL = "postgres://app:secret%zz@db/app" }, wantErr: database.ErrMalformedURL},
		{name: "implicit_transport", mutate: func(c *database.Config) { c.URL = "postgres://localhost/app" }, wantErr: database.ErrImplicitTransport},
		{name: "fallback_transport", mutate: func(c *database.Config) { c.URL = "postgres://localhost/app?sslmode=prefer" }, wantErr: database.ErrImplicitTransport},
		{name: "plaintext_by_choice", mutate: func(c *database.Config) { c.URL = "postgres://localhost/app?sslmode=disable" }},
		{name: "zero_max", mutate: func(c *database.Config) { c.MaxConnections = 0 }, wantErr: database.ErrInvalidPoolBounds},
		{name: "min_above_max", mutate: func(c *database.Config) { c.MinConnections = 11 }, wantErr: database.ErrInvalidPoolBounds},
		{name: "zero_timeout", mutate: func(c *database.Config) { c.ConnectTimeout = 0 }, wantErr: database.ErrInvalidConnTimeout},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := valid
			tt.mutate(&cfg)

			if err := cfg.Validate(); !errors.Is(err, tt.wantErr) {
				t.Errorf("Validate() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestDefaultConfigRejectsOutOfRangePool(t *testing.T) {
	t.Setenv("DATABASE_MAX_CONNS", "99999999")

	if _, err := database.DefaultConfig(); !errors.Is(err, database.ErrInvalidPoolBounds) {
		t.Errorf("DefaultConfig() error = %v, want %v", err, database.ErrInvalidPoolBounds)
	}
}

func TestConnectRejectsInvalidConfig(t *testing.T) {
	if _, err := database.Connect(t.Context(), database.Config{}); !errors.Is(err, database.ErrMissingURL) {
		t.Errorf("Connect() error = %v, want %v", err, database.ErrMissingURL)
	}
}
