package push

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/vinnedev/boilerplates/go/event-worker/config"
)

var ErrInvalidConfig = errors.New("invalid push config")

const (
	minTokenLength = 32
	maxWaitTimeout = 10 * time.Second
)

type Config struct {
	Path         string
	BearerToken  string
	MaxBodyBytes int64
	WaitTimeout  time.Duration
}

func DefaultConfig() (Config, error) {
	maxBodyBytes, err := config.Int("PUSH_MAX_BODY_BYTES", 120000)
	if err != nil {
		return Config{}, err
	}

	waitTimeout, err := config.Duration("PUSH_WAIT_TIMEOUT", 5*time.Second)
	if err != nil {
		return Config{}, err
	}

	return Config{
		Path:         config.String("PUSH_PATH", "/internal/events"),
		BearerToken:  config.String("PUSH_BEARER_TOKEN", ""),
		MaxBodyBytes: int64(maxBodyBytes),
		WaitTimeout:  waitTimeout,
	}, nil
}

func (c Config) Validate() error {
	if !strings.HasPrefix(c.Path, "/") || strings.ContainsAny(c.Path, " {}") {
		return fmt.Errorf("%w: path must start with a slash and hold no spaces or braces", ErrInvalidConfig)
	}

	if len(c.BearerToken) < minTokenLength {
		return fmt.Errorf("%w: bearer token must have at least %d characters", ErrInvalidConfig, minTokenLength)
	}

	if c.MaxBodyBytes < 1 {
		return fmt.Errorf("%w: body limit must be positive", ErrInvalidConfig)
	}

	if c.WaitTimeout <= 0 || c.WaitTimeout > maxWaitTimeout {
		return fmt.Errorf("%w: wait timeout must be positive and at most %s", ErrInvalidConfig, maxWaitTimeout)
	}

	return nil
}
