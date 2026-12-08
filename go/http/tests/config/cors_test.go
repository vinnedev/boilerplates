package config_test

import (
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/vinnedev/boilerplates/go/http/config"
)

func TestCorsAllowedOrigins(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want []string
	}{
		{name: "unset_allows_no_origin", raw: "", want: []string{}},
		{name: "single", raw: "https://app.example.com", want: []string{"https://app.example.com"}},
		{
			name: "list_is_normalized",
			raw:  " https://app.example.com/ , ,https://admin.example.com",
			want: []string{"https://app.example.com", "https://admin.example.com"},
		},
		{name: "wildcard", raw: "*", want: []string{"*"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("ALLOWED_ORIGINS", tt.raw)

			if diff := cmp.Diff(tt.want, config.CorsAllowedOrigins()); diff != "" {
				t.Errorf("CorsAllowedOrigins() with %q mismatch (-want +got):\n%s", tt.raw, diff)
			}
		})
	}
}

func TestLoadValidatesCorsOrigins(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		wantErr error
	}{
		{name: "unset", raw: ""},
		{name: "origins", raw: "https://app.example.com, http://localhost:3000/"},
		{name: "wildcard", raw: "*"},
		{name: "missing_scheme", raw: "app.example.com", wantErr: config.ErrInvalid},
		{name: "path", raw: "https://app.example.com/admin", wantErr: config.ErrInvalid},
		{name: "wildcard_subdomain", raw: "https://*.example.com", wantErr: config.ErrInvalid},
		{name: "credentials", raw: originWithCredentials(), wantErr: config.ErrInvalid},
		{name: "other_scheme", raw: "file://app.example.com", wantErr: config.ErrInvalid},
		{name: "wildcard_with_other_entries", raw: "https://app.example.com,*", wantErr: config.ErrInvalid},
		{name: "one_bad_entry", raw: "https://app.example.com,null", wantErr: config.ErrInvalid},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", connectionURL("localhost:5432"))
			t.Setenv("ALLOWED_ORIGINS", tt.raw)

			_, err := config.Load()
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Load() with ALLOWED_ORIGINS=%q error = %v, want %v", tt.raw, err, tt.wantErr)
			}

			if err != nil && (!strings.Contains(err.Error(), "ALLOWED_ORIGINS") || strings.Contains(err.Error(), "local-value")) {
				t.Errorf("Load() error = %q, want it to name ALLOWED_ORIGINS and no configured value", err)
			}
		})
	}
}

func originWithCredentials() string {
	origin := url.URL{Scheme: "https", User: url.UserPassword("user", "local-value"), Host: "app.example.com"}

	return origin.String()
}
