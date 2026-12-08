package pubsub_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker/pubsub"
)

func validConfig() pubsub.Config {
	return pubsub.Config{
		ProjectID:              "project",
		Subscription:           "events-worker",
		Topic:                  "events",
		DeadLetterTopic:        "events-dlq",
		MaxOutstandingMessages: 4,
		MaxExtension:           10 * time.Minute,
		ReceiveRetryDelay:      5 * time.Second,
	}
}

func TestConfigValidate(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*pubsub.Config)
		wantOK bool
	}{
		{name: "valid", mutate: func(*pubsub.Config) {}, wantOK: true},
		{name: "subscriber_without_topic", mutate: func(c *pubsub.Config) { c.Topic = "" }, wantOK: true},
		{name: "missing_project", mutate: func(c *pubsub.Config) { c.ProjectID = "" }},
		{name: "missing_subscription", mutate: func(c *pubsub.Config) { c.Subscription = "" }},
		{name: "missing_dead_letter_topic", mutate: func(c *pubsub.Config) { c.DeadLetterTopic = "" }},
		{name: "zero_max_outstanding", mutate: func(c *pubsub.Config) { c.MaxOutstandingMessages = 0 }},
		{name: "unbounded_max_outstanding", mutate: func(c *pubsub.Config) { c.MaxOutstandingMessages = -1 }},
		{name: "zero_max_extension", mutate: func(c *pubsub.Config) { c.MaxExtension = 0 }},
		{name: "zero_receive_retry_delay", mutate: func(c *pubsub.Config) { c.ReceiveRetryDelay = 0 }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validConfig()
			tt.mutate(&cfg)

			err := cfg.Validate()
			if (err == nil) != tt.wantOK {
				t.Errorf("Validate() error = %v, want ok = %t", err, tt.wantOK)
			}

			if err != nil && !errors.Is(err, pubsub.ErrInvalidConfig) {
				t.Errorf("Validate() error = %v, want errors.Is ErrInvalidConfig", err)
			}
		})
	}
}

func TestConstructorsRejectInvalidConfig(t *testing.T) {
	withoutTopic := validConfig()
	withoutTopic.Topic = ""

	withoutSubscription := validConfig()
	withoutSubscription.Subscription = ""

	if _, err := pubsub.NewPublisher(t.Context(), withoutTopic); !errors.Is(err, pubsub.ErrInvalidConfig) {
		t.Errorf("NewPublisher() without topic error = %v, want ErrInvalidConfig", err)
	}

	if _, err := pubsub.NewSubscriber(t.Context(), withoutSubscription, quietLogger()); !errors.Is(err, pubsub.ErrInvalidConfig) {
		t.Errorf("NewSubscriber() without subscription error = %v, want ErrInvalidConfig", err)
	}
}

func TestDefaultConfig(t *testing.T) {
	t.Setenv("PUBSUB_PROJECT_ID", "project")
	t.Setenv("PUBSUB_SUBSCRIPTION", "events-worker")
	t.Setenv("PUBSUB_TOPIC", "events")
	t.Setenv("PUBSUB_DLQ_TOPIC", "events-dlq")
	t.Setenv("PUBSUB_MAX_OUTSTANDING_MESSAGES", "")
	t.Setenv("PUBSUB_MAX_EXTENSION", "")
	t.Setenv("PUBSUB_RECEIVE_RETRY_DELAY", "")
	t.Setenv("WORKER_CONCURRENCY", "7")

	got, err := pubsub.DefaultConfig()
	if err != nil {
		t.Fatalf("DefaultConfig() error = %v, want nil", err)
	}

	want := pubsub.Config{
		ProjectID:              "project",
		Subscription:           "events-worker",
		Topic:                  "events",
		DeadLetterTopic:        "events-dlq",
		MaxOutstandingMessages: 7,
		MaxExtension:           10 * time.Minute,
		ReceiveRetryDelay:      5 * time.Second,
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("DefaultConfig() mismatch (-want +got):\n%s", diff)
	}

	t.Setenv("PUBSUB_MAX_OUTSTANDING_MESSAGES", "2")

	overridden, err := pubsub.DefaultConfig()
	if err != nil {
		t.Fatalf("DefaultConfig() error = %v, want nil", err)
	}

	if got, want := overridden.MaxOutstandingMessages, 2; got != want {
		t.Errorf("DefaultConfig().MaxOutstandingMessages = %d, want %d", got, want)
	}

	t.Setenv("PUBSUB_MAX_EXTENSION", "soon")

	if _, err := pubsub.DefaultConfig(); err == nil {
		t.Error("DefaultConfig() with an invalid PUBSUB_MAX_EXTENSION = nil, want an error")
	}
}
