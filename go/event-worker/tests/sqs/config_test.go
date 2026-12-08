package sqs_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker/sqs"
)

func validConfig() sqs.Config {
	return sqs.Config{
		QueueURL:           "https://sqs.us-east-1.amazonaws.com/123456789012/events",
		DeadLetterQueueURL: "https://sqs.us-east-1.amazonaws.com/123456789012/events-dlq",
		Region:             "us-east-1",
		WaitTime:           20 * time.Second,
		VisibilityTimeout:  2 * time.Minute,
		MaxMessages:        4,
		ProcessingTimeout:  40 * time.Second,
		ReceiveErrorDelay:  5 * time.Second,
		DeadLetterBackoff:  30 * time.Second,
	}
}

func TestConfigValidate(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*sqs.Config)
		wantOK bool
	}{
		{name: "valid", mutate: func(*sqs.Config) {}, wantOK: true},
		{name: "local_endpoint", mutate: func(c *sqs.Config) { c.Endpoint = "http://localhost:9324" }, wantOK: true},
		{name: "zero_wait_time", mutate: func(c *sqs.Config) { c.WaitTime = 0 }},
		{name: "fifo_pair", mutate: func(c *sqs.Config) {
			c.QueueURL += ".fifo"
			c.DeadLetterQueueURL += ".fifo"
			c.MaxMessages = 1
		}, wantOK: true},
		{name: "fifo_queue_standard_dlq", mutate: func(c *sqs.Config) { c.QueueURL += ".fifo"; c.MaxMessages = 1 }},
		{name: "fifo_batch_above_one", mutate: func(c *sqs.Config) { c.QueueURL += ".fifo"; c.DeadLetterQueueURL += ".fifo" }},
		{name: "visibility_within_processing_plus_wait", mutate: func(c *sqs.Config) { c.VisibilityTimeout = time.Minute }},
		{name: "ten_messages", mutate: func(c *sqs.Config) { c.MaxMessages = 10 }, wantOK: true},
		{name: "missing_queue_url", mutate: func(c *sqs.Config) { c.QueueURL = "" }},
		{name: "missing_dead_letter_url", mutate: func(c *sqs.Config) { c.DeadLetterQueueURL = "" }},
		{name: "relative_queue_url", mutate: func(c *sqs.Config) { c.QueueURL = "events" }},
		{name: "endpoint_without_scheme", mutate: func(c *sqs.Config) { c.Endpoint = "localhost:9324" }},
		{name: "endpoint_with_unknown_scheme", mutate: func(c *sqs.Config) { c.Endpoint = "ftp://localhost:9324" }},
		{name: "zero_messages", mutate: func(c *sqs.Config) { c.MaxMessages = 0 }},
		{name: "eleven_messages", mutate: func(c *sqs.Config) { c.MaxMessages = 11 }},
		{name: "wait_time_above_limit", mutate: func(c *sqs.Config) { c.WaitTime = 21 * time.Second }},
		{name: "fractional_wait_time", mutate: func(c *sqs.Config) { c.WaitTime = 1500 * time.Millisecond }},
		{name: "visibility_above_limit", mutate: func(c *sqs.Config) { c.VisibilityTimeout = 13 * time.Hour }},
		{name: "fractional_visibility", mutate: func(c *sqs.Config) { c.VisibilityTimeout = 90500 * time.Millisecond }},
		{name: "visibility_equal_to_processing", mutate: func(c *sqs.Config) { c.VisibilityTimeout = 40 * time.Second }},
		{name: "missing_processing_timeout", mutate: func(c *sqs.Config) { c.ProcessingTimeout = 0 }},
		{name: "zero_receive_error_delay", mutate: func(c *sqs.Config) { c.ReceiveErrorDelay = 0 }},
		{name: "zero_dead_letter_backoff", mutate: func(c *sqs.Config) { c.DeadLetterBackoff = 0 }},
		{name: "queue_url_with_user_info", mutate: func(c *sqs.Config) {
			c.QueueURL = "https://user:secret@sqs.us-east-1.amazonaws.com/123456789012/events"
		}},
		{name: "endpoint_with_query", mutate: func(c *sqs.Config) { c.Endpoint = "http://localhost:9324/?token=x" }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validConfig()
			tt.mutate(&cfg)

			err := cfg.Validate()
			if (err == nil) != tt.wantOK {
				t.Fatalf("Validate() error = %v, want ok = %t", err, tt.wantOK)
			}

			if err != nil && !errors.Is(err, sqs.ErrInvalidConfig) {
				t.Errorf("Validate() error = %v, want errors.Is %v", err, sqs.ErrInvalidConfig)
			}
		})
	}
}

func TestConfigForWorker(t *testing.T) {
	tests := []struct {
		name        string
		configured  int
		concurrency int
		want        int
	}{
		{name: "defaults_to_concurrency", configured: 0, concurrency: 4, want: 4},
		{name: "never_above_ten", configured: 0, concurrency: 32, want: 10},
		{name: "explicit_below_concurrency", configured: 2, concurrency: 8, want: 2},
		{name: "explicit_capped_by_concurrency", configured: 8, concurrency: 3, want: 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validConfig()
			cfg.MaxMessages = tt.configured

			got := cfg.ForWorker(tt.concurrency, 40*time.Second)

			if got.MaxMessages != tt.want {
				t.Errorf("ForWorker(%d).MaxMessages = %d, want %d", tt.concurrency, got.MaxMessages, tt.want)
			}

			if got.ProcessingTimeout != 40*time.Second {
				t.Errorf("ForWorker().ProcessingTimeout = %v, want %v", got.ProcessingTimeout, 40*time.Second)
			}
		})
	}
}

func TestDefaultConfig(t *testing.T) {
	t.Setenv("SQS_QUEUE_URL", "https://sqs.eu-west-1.amazonaws.com/123456789012/events")
	t.Setenv("SQS_DLQ_URL", "https://sqs.eu-west-1.amazonaws.com/123456789012/events-dlq")
	t.Setenv("SQS_REGION", "eu-west-1")
	t.Setenv("SQS_ENDPOINT", "")
	t.Setenv("SQS_WAIT_TIME", "")
	t.Setenv("SQS_VISIBILITY_TIMEOUT", "")
	t.Setenv("SQS_MAX_MESSAGES", "")
	t.Setenv("SQS_RECEIVE_ERROR_DELAY", "")
	t.Setenv("SQS_DEAD_LETTER_BACKOFF", "")

	got, err := sqs.DefaultConfig()
	if err != nil {
		t.Fatalf("DefaultConfig() error = %v, want nil", err)
	}

	want := sqs.Config{
		QueueURL:           "https://sqs.eu-west-1.amazonaws.com/123456789012/events",
		DeadLetterQueueURL: "https://sqs.eu-west-1.amazonaws.com/123456789012/events-dlq",
		Region:             "eu-west-1",
		WaitTime:           20 * time.Second,
		VisibilityTimeout:  2 * time.Minute,
		ReceiveErrorDelay:  5 * time.Second,
		DeadLetterBackoff:  30 * time.Second,
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("DefaultConfig() mismatch (-want +got):\n%s", diff)
	}

	if err := got.ForWorker(4, 40*time.Second).Validate(); err != nil {
		t.Errorf("DefaultConfig().ForWorker(4, 40s).Validate() = %v, want nil", err)
	}
}

func TestForWorkerReceivesOneMessageOnFIFO(t *testing.T) {
	cfg := validConfig()
	cfg.QueueURL += ".fifo"
	cfg.DeadLetterQueueURL += ".fifo"
	cfg.MaxMessages = 0

	got := cfg.ForWorker(8, 40*time.Second)

	if got.MaxMessages != 1 {
		t.Errorf("ForWorker(8) on a FIFO queue MaxMessages = %d, want 1", got.MaxMessages)
	}

	if err := got.Validate(); err != nil {
		t.Errorf("ForWorker(8).Validate() on a FIFO queue = %v, want nil", err)
	}
}

func TestDefaultConfigRejectsMaxMessagesOutOfRange(t *testing.T) {
	t.Setenv("SQS_MAX_MESSAGES", "50")

	if _, err := sqs.DefaultConfig(); !errors.Is(err, sqs.ErrInvalidConfig) {
		t.Errorf("DefaultConfig() with SQS_MAX_MESSAGES=50 error = %v, want %v", err, sqs.ErrInvalidConfig)
	}
}

func TestDefaultConfigRejectsMalformedDuration(t *testing.T) {
	t.Setenv("SQS_VISIBILITY_TIMEOUT", "two minutes")

	if _, err := sqs.DefaultConfig(); err == nil {
		t.Error("DefaultConfig() with SQS_VISIBILITY_TIMEOUT=\"two minutes\" error = nil, want an error")
	}
}

func TestRetryVisibility(t *testing.T) {
	tests := []struct {
		name  string
		delay time.Duration
		held  time.Duration
		want  int32
	}{
		{name: "whole_seconds", delay: 3 * time.Second, want: 3},
		{name: "rounds_up", delay: 1500 * time.Millisecond, want: 2},
		{name: "zero", delay: 0, want: 0},
		{name: "negative", delay: -time.Second, want: 0},
		{name: "clamped_to_twelve_hours", delay: 24 * time.Hour, want: 43200},
		{name: "clamped_by_time_held", delay: 24 * time.Hour, held: time.Hour, want: 39600},
		{name: "nothing_left", delay: time.Second, held: 12 * time.Hour, want: 0},
		{name: "partial_second_left", delay: time.Hour, held: 12*time.Hour - 500*time.Millisecond, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sqs.RetryVisibility(tt.delay, tt.held); got != tt.want {
				t.Errorf("RetryVisibility(%v, %v) = %d, want %d", tt.delay, tt.held, got, tt.want)
			}
		})
	}
}
