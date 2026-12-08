package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinnedev/boilerplates/go/event-worker/config"
)

func TestString(t *testing.T) {
	tests := []struct {
		name  string
		value string
		set   bool
		want  string
	}{
		{name: "unset", want: "fallback"},
		{name: "blank", value: "   ", set: true, want: "fallback"},
		{name: "trimmed", value: "  value  ", set: true, want: "value"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.set {
				t.Setenv("CONFIG_TEST_STRING", tt.value)
			}

			if got := config.String("CONFIG_TEST_STRING", "fallback"); got != tt.want {
				t.Errorf("String() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTypedReaders(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		wantInt int
		wantOK  bool
	}{
		{name: "valid", value: "12", wantInt: 12, wantOK: true},
		{name: "malformed", value: "twelve"},
		{name: "decimal", value: "1.5"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("CONFIG_TEST_INT", tt.value)

			got, err := config.Int("CONFIG_TEST_INT", 7)
			if (err == nil) != tt.wantOK {
				t.Fatalf("Int() error = %v, want ok = %t", err, tt.wantOK)
			}

			if got != tt.wantInt {
				t.Errorf("Int() = %d, want %d", got, tt.wantInt)
			}
		})
	}

	if got, err := config.Int("CONFIG_TEST_UNSET_INT", 7); err != nil || got != 7 {
		t.Errorf("Int() unset = %d, %v, want 7, nil", got, err)
	}

	t.Setenv("CONFIG_TEST_BOOL", "true")

	if got, err := config.Bool("CONFIG_TEST_BOOL", false); err != nil || !got {
		t.Errorf("Bool() = %t, %v, want true, nil", got, err)
	}

	t.Setenv("CONFIG_TEST_BOOL", "maybe")

	if _, err := config.Bool("CONFIG_TEST_BOOL", false); err == nil {
		t.Error("Bool() with a malformed value = nil, want an error")
	}

	t.Setenv("CONFIG_TEST_DURATION", "1500ms")

	if got, err := config.Duration("CONFIG_TEST_DURATION", time.Second); err != nil || got != 1500*time.Millisecond {
		t.Errorf("Duration() = %v, %v, want 1.5s, nil", got, err)
	}

	t.Setenv("CONFIG_TEST_DURATION", "soon")

	if _, err := config.Duration("CONFIG_TEST_DURATION", time.Second); err == nil {
		t.Error("Duration() with a malformed value = nil, want an error")
	}
}

func TestLoadDotenv(t *testing.T) {
	directory := t.TempDir()

	if err := config.LoadDotenv(filepath.Join(directory, "missing.env")); err != nil {
		t.Errorf("LoadDotenv() of a missing file = %v, want nil", err)
	}

	path := filepath.Join(directory, ".env")

	if err := os.WriteFile(path, []byte("CONFIG_TEST_FROM_FILE=file\nCONFIG_TEST_ALREADY_SET=file\n"), 0o600); err != nil {
		t.Fatalf("write dotenv: %v", err)
	}

	t.Setenv("CONFIG_TEST_ALREADY_SET", "environment")
	t.Setenv("CONFIG_TEST_FROM_FILE", "")

	if err := os.Unsetenv("CONFIG_TEST_FROM_FILE"); err != nil {
		t.Fatalf("unset variable: %v", err)
	}

	if err := config.LoadDotenv(path); err != nil {
		t.Fatalf("LoadDotenv() error = %v, want nil", err)
	}

	if got := config.String("CONFIG_TEST_FROM_FILE", ""); got != "file" {
		t.Errorf("variable from file = %q, want %q", got, "file")
	}

	if got := config.String("CONFIG_TEST_ALREADY_SET", ""); got != "environment" {
		t.Errorf("variable already set = %q, want the environment to win with %q", got, "environment")
	}
}

func TestLoadDotenvDoesNotEchoTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")

	if err := os.WriteFile(path, []byte("LOG-LEVEL=info\nCONFIG_TEST_TOKEN=local-secret\n"), 0o600); err != nil {
		t.Fatalf("write dotenv: %v", err)
	}

	err := config.LoadDotenv(path)
	if !errors.Is(err, config.ErrInvalidDotenv) {
		t.Fatalf("LoadDotenv() error = %v, want %v", err, config.ErrInvalidDotenv)
	}

	if strings.Contains(err.Error(), "local-secret") {
		t.Errorf("LoadDotenv() error = %q, want it without the file content", err)
	}
}
