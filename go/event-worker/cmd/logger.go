package main

import (
	"fmt"
	"log/slog"
	"maps"
	"os"
	"slices"

	"github.com/vinnedev/boilerplates/go/event-worker/config"
)

var logLevels = map[string]slog.Level{
	"debug": slog.LevelDebug,
	"info":  slog.LevelInfo,
	"warn":  slog.LevelWarn,
	"error": slog.LevelError,
}

func newLogger() (*slog.Logger, error) {
	name := config.String("LOG_LEVEL", "info")

	level, ok := logLevels[name]
	if !ok {
		return nil, fmt.Errorf("%w: LOG_LEVEL is %q, want one of %v", errInvalidSettings, name, slices.Sorted(maps.Keys(logLevels)))
	}

	handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level})

	logger := slog.New(handler).With(
		slog.String("service", config.String("SERVICE_NAME", "event-worker")),
		slog.String("version", config.String("APP_VERSION", "dev")),
	)

	return logger, nil
}
