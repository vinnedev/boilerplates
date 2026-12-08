package lib_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/vinnedev/boilerplates/go/http/config"
	"github.com/vinnedev/boilerplates/go/http/lib"
)

func TestNewLogger(t *testing.T) {
	configuration := config.Config{
		Environment: "production",
		ServiceName: "catalog",
		Version:     "1.4.2",
		LogLevel:    slog.LevelInfo,
	}

	var output bytes.Buffer

	logger := lib.NewLogger(&output, configuration)
	ctx := lib.WithRequestContext(context.Background(), slog.String("request_id", "req-1"))
	ctx = lib.WithRequestContext(ctx, slog.String("correlation_id", "corr-1"))

	logger.DebugContext(ctx, "hidden below the configured level")
	logger.With(slog.String("component", "items")).InfoContext(ctx, "item created", slog.Int64("item_id", 7))

	var got map[string]any

	if err := json.Unmarshal(output.Bytes(), &got); err != nil {
		t.Fatalf("NewLogger() output = %q, want one JSON record: %v", output.String(), err)
	}

	delete(got, "time")

	want := map[string]any{
		"level":          "INFO",
		"msg":            "item created",
		"service":        "catalog",
		"environment":    "production",
		"version":        "1.4.2",
		"component":      "items",
		"item_id":        float64(7),
		"request_id":     "req-1",
		"correlation_id": "corr-1",
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("NewLogger() record mismatch (-want +got):\n%s", diff)
	}
}

func TestNewLoggerFormatByEnvironment(t *testing.T) {
	tests := []struct {
		name        string
		environment string
		wantJSON    bool
	}{
		{name: "production", environment: "production", wantJSON: true},
		{name: "staging", environment: "staging", wantJSON: true},
		{name: "unset", environment: "", wantJSON: true},
		{name: "development", environment: "development", wantJSON: false},
		{name: "local", environment: "local", wantJSON: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var output bytes.Buffer

			lib.NewLogger(&output, config.Config{Environment: tt.environment}).Info("started")

			if got := strings.HasPrefix(output.String(), "{"); got != tt.wantJSON {
				t.Errorf("NewLogger(%q) JSON output = %t, want %t: %s", tt.environment, got, tt.wantJSON, output.String())
			}
		})
	}
}
