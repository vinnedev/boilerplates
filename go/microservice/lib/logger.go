package lib

import (
	"io"
	"os"
	"time"

	"example.com/microservice/config"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

var Logger = zerolog.New(io.Discard)

func InitializeLogger(configuration config.Config) {
	level, err := zerolog.ParseLevel(os.Getenv("LOG_LEVEL"))
	if err != nil {
		level = zerolog.InfoLevel
	}

	if os.Getenv("LOG_LEVEL") == "" {
		level = zerolog.InfoLevel
	}

	output := io.Writer(os.Stdout)
	if configuration.Environment == "development" || configuration.Environment == "dev" {
		output = zerolog.ConsoleWriter{
			Out:        os.Stdout,
			TimeFormat: time.RFC3339,
		}
	}

	Logger = zerolog.New(output).
		Level(level).
		With().
		Timestamp().
		Str("service", configuration.ServiceName).
		Str("environment", configuration.Environment).
		Str("version", configuration.Version).
		Logger()
	log.Logger = Logger
}

func WithRequestContext(requestID, correlationID, method, path string) zerolog.Logger {
	return Logger.With().
		Str("request_id", requestID).
		Str("correlation_id", correlationID).
		Str("method", method).
		Str("path", path).
		Logger()
}
