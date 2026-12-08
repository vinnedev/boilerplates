package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/vinnedev/boilerplates/go/http/config"
)

func TestLoadDotenv(t *testing.T) {
	content := "" +
		"# local values\n" +
		"\n" +
		"DOTENV_TEST_PLAIN=from-file\n" +
		"export DOTENV_TEST_EXPORTED = spaced value \n" +
		"DOTENV_TEST_DOUBLE=\"quoted # kept\"\n" +
		"DOTENV_TEST_SINGLE='single quoted'\n" +
		"DOTENV_TEST_QUOTED_NOTE=\"quoted value\" # trailing note\n" +
		"DOTENV_TEST_INNER_QUOTE=\"it's here\"\n" +
		"DOTENV_TEST_EMPTY_QUOTES=\"\"\n" +
		"DOTENV_TEST_COMMENTED=value # trailing note\n" +
		"DOTENV_TEST_URL=https://example.com/search?term=a=b&page=2\n" +
		"DOTENV_TEST_EMPTY=\n" +
		"DOTENV_TEST_PROCESS=from-file\n"

	want := map[string]string{
		"DOTENV_TEST_PLAIN":        "from-file",
		"DOTENV_TEST_EXPORTED":     "spaced value",
		"DOTENV_TEST_DOUBLE":       "quoted # kept",
		"DOTENV_TEST_SINGLE":       "single quoted",
		"DOTENV_TEST_QUOTED_NOTE":  "quoted value",
		"DOTENV_TEST_INNER_QUOTE":  "it's here",
		"DOTENV_TEST_EMPTY_QUOTES": "fallback",
		"DOTENV_TEST_COMMENTED":    "value",
		"DOTENV_TEST_URL":          "https://example.com/search?term=a=b&page=2",
		"DOTENV_TEST_EMPTY":        "fallback",
		"DOTENV_TEST_PROCESS":      "from-process",
	}

	for key := range want {
		unsetAfterTest(t, key)
	}

	t.Setenv("DOTENV_TEST_PROCESS", "from-process")

	if err := config.LoadDotenv(writeDotenv(t, content)); err != nil {
		t.Fatalf("LoadDotenv() error = %v, want nil", err)
	}

	for key, value := range want {
		if got := config.GetEnv(key, "fallback"); got != value {
			t.Errorf("GetEnv(%q) = %q, want %q", key, got, value)
		}
	}
}

func TestLoadDotenvFailures(t *testing.T) {
	tests := []struct {
		name    string
		path    string
		wantErr error
	}{
		{name: "missing_file_is_optional", path: filepath.Join(t.TempDir(), ".env")},
		{name: "line_without_assignment", path: writeDotenv(t, "DOTENV_TEST_BROKEN\n"), wantErr: config.ErrMalformedDotenv},
		{name: "empty_key", path: writeDotenv(t, "=value\n"), wantErr: config.ErrMalformedDotenv},
		{name: "key_with_space", path: writeDotenv(t, "DOTENV TEST=value\n"), wantErr: config.ErrMalformedDotenv},
		{name: "unterminated_quote", path: writeDotenv(t, "DOTENV_TEST_OPEN=\"value\n"), wantErr: config.ErrMalformedDotenv},
		{name: "text_after_closing_quote", path: writeDotenv(t, "DOTENV_TEST_TAIL=\"value\" tail\n"), wantErr: config.ErrMalformedDotenv},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := config.LoadDotenv(tt.path)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("LoadDotenv() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func writeDotenv(t *testing.T, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), ".env")

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}

	return path
}

func unsetAfterTest(t *testing.T, key string) {
	t.Helper()

	t.Cleanup(func() {
		if err := os.Unsetenv(key); err != nil {
			t.Errorf("unset %s: %v", key, err)
		}
	})
}
