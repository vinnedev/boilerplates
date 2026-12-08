package broker

import (
	"fmt"
	"time"

	"github.com/vinnedev/boilerplates/go/event-worker/config"
)

type WorkerConfig struct {
	Concurrency    int
	HandlerTimeout time.Duration
	SettleTimeout  time.Duration
	Retry          RetryPolicy
}

func DefaultWorkerConfig() (WorkerConfig, error) {
	defaults := DefaultRetryPolicy()

	concurrency, err := config.Int("WORKER_CONCURRENCY", 4)
	if err != nil {
		return WorkerConfig{}, err
	}

	handlerTimeout, err := config.Duration("WORKER_HANDLER_TIMEOUT", 30*time.Second)
	if err != nil {
		return WorkerConfig{}, err
	}

	settleTimeout, err := config.Duration("WORKER_SETTLE_TIMEOUT", 10*time.Second)
	if err != nil {
		return WorkerConfig{}, err
	}

	maxAttempts, err := config.Int("RETRY_MAX_ATTEMPTS", defaults.MaxAttempts)
	if err != nil {
		return WorkerConfig{}, err
	}

	baseDelay, err := config.Duration("RETRY_BASE_DELAY", defaults.BaseDelay)
	if err != nil {
		return WorkerConfig{}, err
	}

	maxDelay, err := config.Duration("RETRY_MAX_DELAY", defaults.MaxDelay)
	if err != nil {
		return WorkerConfig{}, err
	}

	return WorkerConfig{
		Concurrency:    concurrency,
		HandlerTimeout: handlerTimeout,
		SettleTimeout:  settleTimeout,
		Retry: RetryPolicy{
			MaxAttempts: maxAttempts,
			BaseDelay:   baseDelay,
			MaxDelay:    maxDelay,
		},
	}, nil
}

func (c WorkerConfig) Validate() error {
	if c.Concurrency < 1 {
		return fmt.Errorf("%w: concurrency must be positive", ErrInvalidConfig)
	}

	if c.HandlerTimeout <= 0 || c.SettleTimeout <= 0 {
		return fmt.Errorf("%w: timeouts must be positive", ErrInvalidConfig)
	}

	if c.Retry.MaxAttempts < 1 {
		return fmt.Errorf("%w: max attempts must be positive", ErrInvalidConfig)
	}

	if c.Retry.BaseDelay <= 0 || c.Retry.MaxDelay < c.Retry.BaseDelay {
		return fmt.Errorf("%w: retry delays are inconsistent", ErrInvalidConfig)
	}

	return nil
}
