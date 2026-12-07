package config

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

var (
	ENV_MODE                = GetEnv("ENV_MODE", "development")
	PORT                    = GetEnv("PORT", "8080")
	SERVICE_NAME            = GetEnv("SERVICE_NAME", "microservice")
	APP_VERSION             = GetEnv("APP_VERSION", "development")
	ALLOWED_ORIGINS         = GetEnv("ALLOWED_ORIGINS", "http://localhost:3000")
	MYSQL_CONNECTION_STRING = GetEnv("MYSQL_CONNECTION_STRING", "")
)

type Config struct {
	Port            string
	ServiceName     string
	Environment     string
	Version         string
	AllowedOrigins  []string
	ShutdownTimeout time.Duration
}

func Load() (Config, error) {
	port, err := validPort(PORT)
	if err != nil {
		return Config{}, err
	}

	shutdownTimeout, err := validDuration(GetEnv("GRACEFUL_SHUTDOWN_TIMEOUT", "15s"))
	if err != nil {
		return Config{}, err
	}

	return Config{
		Port:            port,
		ServiceName:     SERVICE_NAME,
		Environment:     ENV_MODE,
		Version:         APP_VERSION,
		AllowedOrigins:  CorsAllowedOrigins(),
		ShutdownTimeout: shutdownTimeout,
	}, nil
}

func CorsAllowedOrigins() []string {
	values := strings.Split(ALLOWED_ORIGINS, ",")
	origins := make([]string, 0, len(values))

	for _, value := range values {
		origin := strings.TrimSpace(value)
		if origin != "" {
			origins = append(origins, origin)
		}
	}

	if len(origins) == 0 {
		return []string{"*"}
	}

	return origins
}

func MySQLConnectionString() (string, error) {
	if MYSQL_CONNECTION_STRING == "" {
		return "", fmt.Errorf("MYSQL_CONNECTION_STRING: required")
	}

	return MYSQL_CONNECTION_STRING, nil
}

func validPort(raw string) (string, error) {
	port, err := strconv.Atoi(raw)
	if err != nil || port < 1 || port > 65535 {
		return "", fmt.Errorf("PORT: must be between 1 and 65535")
	}

	return strconv.Itoa(port), nil
}

func validDuration(raw string) (time.Duration, error) {
	duration, err := time.ParseDuration(raw)
	if err != nil || duration <= 0 || duration > 2*time.Minute {
		return 0, fmt.Errorf("GRACEFUL_SHUTDOWN_TIMEOUT: must be greater than zero and no more than two minutes")
	}

	return duration, nil
}
