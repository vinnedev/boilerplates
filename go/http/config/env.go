package config

import (
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	ErrRequired = errors.New("required")
	ErrInvalid  = errors.New("invalid value")
)

var logLevels = map[string]slog.Level{
	"debug": slog.LevelDebug,
	"info":  slog.LevelInfo,
	"warn":  slog.LevelWarn,
	"error": slog.LevelError,
}

type Config struct {
	Environment     string
	ServiceName     string
	Version         string
	LogLevel        slog.Level
	Host            string
	Port            int
	RequestTimeout  time.Duration
	ShutdownDelay   time.Duration
	ShutdownTimeout time.Duration
	MaxBodyBytes    int64
	Database        Database
}

type Database struct {
	URL             string
	ReaderURL       string
	MigrationURL    string
	ApplicationName string
	MaxConnections  int32
	MinConnections  int32
	ConnectTimeout  time.Duration
	MaxConnLifetime time.Duration
	MaxConnIdleTime time.Duration
}

func Load() (Config, error) {
	values := &reader{}
	values.corsOrigins()

	configuration := Config{
		Environment:     GetEnv("ENV_MODE", "production"),
		ServiceName:     GetEnv("SERVICE_NAME", "http-service"),
		Version:         GetEnv("APP_VERSION", "dev"),
		LogLevel:        values.logLevel("LOG_LEVEL", "info"),
		Host:            values.address("HOST"),
		Port:            int(values.integer("PORT", 8080, 1, 65535)),
		RequestTimeout:  values.duration("REQUEST_TIMEOUT", 10*time.Second, time.Second, 5*time.Minute),
		ShutdownDelay:   values.duration("SHUTDOWN_DELAY", 0, 0, time.Minute),
		ShutdownTimeout: values.duration("GRACEFUL_SHUTDOWN_TIMEOUT", 15*time.Second, time.Second, 10*time.Minute),
		MaxBodyBytes:    values.integer("MAX_BODY_BYTES", 1<<20, 1, 64<<20),
		Database: Database{
			URL:             values.required("DATABASE_URL"),
			ReaderURL:       GetEnv("DATABASE_READER_URL", ""),
			MigrationURL:    GetEnv("DATABASE_MIGRATION_URL", GetEnv("DATABASE_URL", "")),
			ApplicationName: GetEnv("SERVICE_NAME", "http-service"),
			MaxConnections:  values.integer32("DATABASE_MAX_CONNS", 10, 1, 1000),
			MinConnections:  values.integer32("DATABASE_MIN_CONNS", 1, 0, 1000),
			ConnectTimeout:  values.duration("DATABASE_CONNECT_TIMEOUT", 10*time.Second, time.Second, time.Minute),
			MaxConnLifetime: values.duration("DATABASE_MAX_CONN_LIFETIME", 30*time.Minute, time.Minute, 24*time.Hour),
			MaxConnIdleTime: values.duration("DATABASE_MAX_CONN_IDLE_TIME", 5*time.Minute, time.Second, 24*time.Hour),
		},
	}

	if configuration.ShutdownTimeout < configuration.RequestTimeout {
		values.reject("GRACEFUL_SHUTDOWN_TIMEOUT", "must not be shorter than REQUEST_TIMEOUT")
	}

	if configuration.Database.MinConnections > configuration.Database.MaxConnections {
		values.reject("DATABASE_MIN_CONNS", "must not exceed DATABASE_MAX_CONNS")
	}

	if err := errors.Join(values.problems...); err != nil {
		return Config{}, err
	}

	return configuration, nil
}

type reader struct {
	problems []error
}

func (values *reader) reject(key, rule string) {
	values.problems = append(values.problems, fmt.Errorf("%s: %w: %s", key, ErrInvalid, rule))
}

func (values *reader) required(key string) string {
	value := GetEnv(key, "")
	if value == "" {
		values.problems = append(values.problems, fmt.Errorf("%s: %w", key, ErrRequired))
	}

	return value
}

func (values *reader) address(key string) string {
	raw := GetEnv(key, "")
	if raw == "" {
		return ""
	}

	if _, err := netip.ParseAddr(raw); err != nil {
		values.reject(key, "must be an IP address, or empty to listen on every interface")

		return ""
	}

	return raw
}

func (values *reader) logLevel(key, fallback string) slog.Level {
	level, known := logLevels[strings.ToLower(GetEnv(key, fallback))]
	if !known {
		values.reject(key, "must be one of "+strings.Join(logLevelNames(), ", "))
	}

	return level
}

func (values *reader) integer(key string, fallback, minimum, maximum int64) int64 {
	raw := GetEnv(key, "")
	if raw == "" {
		return fallback
	}

	parsed, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || parsed < minimum || parsed > maximum {
		values.reject(key, fmt.Sprintf("must be an integer between %d and %d", minimum, maximum))

		return fallback
	}

	return parsed
}

func (values *reader) integer32(key string, fallback, minimum, maximum int32) int32 {
	parsed := values.integer(key, int64(fallback), int64(minimum), int64(maximum))
	if parsed < math.MinInt32 || parsed > math.MaxInt32 {
		return fallback
	}

	return int32(parsed)
}

func (values *reader) duration(key string, fallback, minimum, maximum time.Duration) time.Duration {
	raw := GetEnv(key, "")
	if raw == "" {
		return fallback
	}

	parsed, err := time.ParseDuration(raw)
	if err != nil || parsed < minimum || parsed > maximum {
		values.reject(key, fmt.Sprintf("must be a duration between %s and %s", minimum, maximum))

		return fallback
	}

	return parsed
}

func logLevelNames() []string {
	names := make([]string, 0, len(logLevels))
	for name := range logLevels {
		names = append(names, name)
	}

	sort.Strings(names)

	return names
}
