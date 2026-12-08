package broker_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
)

func validWorkerConfig() broker.WorkerConfig {
	return broker.WorkerConfig{
		Concurrency:    2,
		HandlerTimeout: time.Second,
		SettleTimeout:  time.Second,
		Retry:          broker.RetryPolicy{MaxAttempts: 3, BaseDelay: time.Millisecond, MaxDelay: 5 * time.Millisecond},
	}
}

func TestWorkerConfigValidate(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*broker.WorkerConfig)
		wantErr error
	}{
		{name: "valid", mutate: func(*broker.WorkerConfig) {}},
		{name: "zero_concurrency", mutate: func(c *broker.WorkerConfig) { c.Concurrency = 0 }, wantErr: broker.ErrInvalidConfig},
		{name: "zero_handler_timeout", mutate: func(c *broker.WorkerConfig) { c.HandlerTimeout = 0 }, wantErr: broker.ErrInvalidConfig},
		{name: "zero_settle_timeout", mutate: func(c *broker.WorkerConfig) { c.SettleTimeout = 0 }, wantErr: broker.ErrInvalidConfig},
		{name: "zero_attempts", mutate: func(c *broker.WorkerConfig) { c.Retry.MaxAttempts = 0 }, wantErr: broker.ErrInvalidConfig},
		{name: "zero_base_delay", mutate: func(c *broker.WorkerConfig) { c.Retry.BaseDelay = 0 }, wantErr: broker.ErrInvalidConfig},
		{name: "max_below_base", mutate: func(c *broker.WorkerConfig) { c.Retry.MaxDelay = time.Microsecond }, wantErr: broker.ErrInvalidConfig},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validWorkerConfig()
			tt.mutate(&cfg)

			if err := cfg.Validate(); !errors.Is(err, tt.wantErr) {
				t.Errorf("Validate() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestDefaultWorkerConfig(t *testing.T) {
	t.Setenv("WORKER_CONCURRENCY", "8")
	t.Setenv("WORKER_HANDLER_TIMEOUT", "45s")
	t.Setenv("WORKER_SETTLE_TIMEOUT", "3s")
	t.Setenv("RETRY_MAX_ATTEMPTS", "6")
	t.Setenv("RETRY_BASE_DELAY", "250ms")
	t.Setenv("RETRY_MAX_DELAY", "1m")

	got, err := broker.DefaultWorkerConfig()
	if err != nil {
		t.Fatalf("DefaultWorkerConfig() error = %v, want nil", err)
	}

	want := broker.WorkerConfig{
		Concurrency:    8,
		HandlerTimeout: 45 * time.Second,
		SettleTimeout:  3 * time.Second,
		Retry:          broker.RetryPolicy{MaxAttempts: 6, BaseDelay: 250 * time.Millisecond, MaxDelay: time.Minute},
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("DefaultWorkerConfig() mismatch (-want +got):\n%s", diff)
	}
}

func TestDefaultWorkerConfigRejectsMalformedValue(t *testing.T) {
	t.Setenv("WORKER_CONCURRENCY", "many")

	if _, err := broker.DefaultWorkerConfig(); err == nil {
		t.Error("DefaultWorkerConfig() with WORKER_CONCURRENCY=many = nil, want an error")
	}
}
