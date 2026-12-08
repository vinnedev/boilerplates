package database

import (
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/vinnedev/boilerplates/go/event-worker/config"
)

var (
	ErrMissingURL         = errors.New("database url is required")
	ErrInvalidPoolBounds  = errors.New("database pool bounds are invalid")
	ErrInvalidConnTimeout = errors.New("database connect timeout must be positive")
	ErrMalformedURL       = errors.New("database url cannot be parsed")
	ErrImplicitTransport  = errors.New("database url must set sslmode to disable, require, verify-ca or verify-full")
)

var transportModes = map[string]struct{}{
	"disable":     {},
	"require":     {},
	"verify-ca":   {},
	"verify-full": {},
}

const maxPoolSize = 1 << 15

type Config struct {
	URL             string
	ApplicationName string
	MaxConnections  int32
	MinConnections  int32
	ConnectTimeout  time.Duration
}

func DefaultConfig() (Config, error) {
	maxConnections, err := config.Int("DATABASE_MAX_CONNS", 10)
	if err != nil {
		return Config{}, err
	}

	minConnections, err := config.Int("DATABASE_MIN_CONNS", 1)
	if err != nil {
		return Config{}, err
	}

	connectTimeout, err := config.Duration("DATABASE_CONNECT_TIMEOUT", 10*time.Second)
	if err != nil {
		return Config{}, err
	}

	if maxConnections < 0 || maxConnections > maxPoolSize || minConnections < 0 || minConnections > maxPoolSize {
		return Config{}, fmt.Errorf("%w: accepted range is 0 to %d", ErrInvalidPoolBounds, maxPoolSize)
	}

	return Config{
		URL:             config.String("DATABASE_URL", ""),
		ApplicationName: config.String("SERVICE_NAME", "event-worker"),
		MaxConnections:  int32(maxConnections),
		MinConnections:  int32(minConnections),
		ConnectTimeout:  connectTimeout,
	}, nil
}

func (c Config) Validate() error {
	if c.URL == "" {
		return ErrMissingURL
	}

	parsed, err := url.Parse(c.URL)
	if err != nil {
		return ErrMalformedURL
	}

	if _, explicit := transportModes[parsed.Query().Get("sslmode")]; !explicit {
		return ErrImplicitTransport
	}

	if c.MaxConnections < 1 || c.MinConnections < 0 || c.MinConnections > c.MaxConnections {
		return ErrInvalidPoolBounds
	}

	if c.ConnectTimeout <= 0 {
		return ErrInvalidConnTimeout
	}

	return nil
}
