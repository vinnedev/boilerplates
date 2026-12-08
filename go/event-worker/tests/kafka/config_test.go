package kafka_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker/kafka"
)

const secret = "s3cr3t-value"

func validConfig() kafka.Config {
	cfg := baseConfig("events")
	cfg.Brokers = []string{"localhost:9092"}

	return cfg
}

func TestConfigValidate(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*kafka.Config)
		wantOK bool
	}{
		{name: "valid", mutate: func(*kafka.Config) {}, wantOK: true},
		{name: "missing_brokers", mutate: func(c *kafka.Config) { c.Brokers = nil }},
		{name: "empty_broker", mutate: func(c *kafka.Config) { c.Brokers = []string{""} }},
		{name: "broker_with_scheme", mutate: func(c *kafka.Config) { c.Brokers = []string{"kafka://localhost:9092"} }},
		{name: "broker_with_credentials", mutate: func(c *kafka.Config) { c.Brokers = []string{"user:" + secret + "@localhost:9092"} }},
		{name: "missing_topic", mutate: func(c *kafka.Config) { c.Topic = "" }},
		{name: "topic_with_invalid_characters", mutate: func(c *kafka.Config) { c.Topic = "events/v1" }},
		{name: "topic_too_long", mutate: func(c *kafka.Config) { c.Topic = strings.Repeat("a", 250) }},
		{name: "missing_retry_topic", mutate: func(c *kafka.Config) { c.RetryTopic = "" }},
		{name: "retry_topic_equals_topic", mutate: func(c *kafka.Config) { c.RetryTopic = c.Topic }},
		{name: "dead_letter_topic_equals_retry_topic", mutate: func(c *kafka.Config) { c.DeadLetterTopic = c.RetryTopic }},
		{name: "missing_group", mutate: func(c *kafka.Config) { c.GroupID = "" }},
		{name: "group_too_long", mutate: func(c *kafka.Config) { c.GroupID = strings.Repeat("g", 256) }},
		{name: "missing_client_id", mutate: func(c *kafka.Config) { c.ClientID = "" }},
		{name: "zero_max_in_flight", mutate: func(c *kafka.Config) { c.MaxInFlight = 0 }},
		{name: "zero_commit_interval", mutate: func(c *kafka.Config) { c.CommitInterval = 0 }},
		{name: "zero_settle_timeout", mutate: func(c *kafka.Config) { c.SettleTimeout = 0 }},
		{name: "zero_reconnect_delay", mutate: func(c *kafka.Config) { c.ReconnectDelay = 0 }},
		{name: "reconnect_delay_too_short", mutate: func(c *kafka.Config) { c.ReconnectDelay = time.Millisecond }},
		{name: "zero_max_retry_delay", mutate: func(c *kafka.Config) { c.MaxRetryDelay = 0 }},
		{name: "commit_interval_too_short", mutate: func(c *kafka.Config) { c.CommitInterval = time.Microsecond }},
		{name: "unknown_sasl_mechanism", mutate: func(c *kafka.Config) { setSASL(c, "GSSAPI", true) }},
		{name: "sasl_without_password", mutate: func(c *kafka.Config) { setSASL(c, "SCRAM-SHA-512", true); c.SASLPassword = "" }},
		{name: "credentials_without_mechanism", mutate: func(c *kafka.Config) { setSASL(c, "", true) }},
		{name: "plain_without_tls", mutate: func(c *kafka.Config) { setSASL(c, "PLAIN", false) }},
		{name: "plain_with_tls", mutate: func(c *kafka.Config) { setSASL(c, "PLAIN", true) }, wantOK: true},
		{name: "scram_sha_256", mutate: func(c *kafka.Config) { setSASL(c, "SCRAM-SHA-256", false) }, wantOK: true},
		{name: "scram_sha_512_with_tls", mutate: func(c *kafka.Config) { setSASL(c, "SCRAM-SHA-512", true) }, wantOK: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validConfig()
			tt.mutate(&cfg)

			err := cfg.Validate()
			if (err == nil) != tt.wantOK {
				t.Fatalf("Validate() error = %v, want ok = %t", err, tt.wantOK)
			}

			if err == nil {
				return
			}

			if !errors.Is(err, kafka.ErrInvalidConfig) {
				t.Errorf("Validate() error = %v, want it to wrap %v", err, kafka.ErrInvalidConfig)
			}

			if strings.Contains(err.Error(), secret) {
				t.Errorf("Validate() error = %v, want no credential in the message", err)
			}
		})
	}
}

func TestDefaultConfig(t *testing.T) {
	for _, key := range []string{
		"KAFKA_RETRY_TOPIC", "KAFKA_DLQ_TOPIC", "KAFKA_GROUP_ID", "KAFKA_MAX_IN_FLIGHT", "KAFKA_COMMIT_INTERVAL",
		"KAFKA_RECONNECT_DELAY", "KAFKA_AUTO_CREATE_TOPICS", "KAFKA_TLS", "KAFKA_SASL_MECHANISM",
		"KAFKA_SASL_USERNAME", "KAFKA_SASL_PASSWORD", "WORKER_SETTLE_TIMEOUT", "RETRY_MAX_DELAY",
	} {
		t.Setenv(key, "")
	}

	t.Setenv("SERVICE_NAME", "billing-worker")
	t.Setenv("WORKER_CONCURRENCY", "8")
	t.Setenv("KAFKA_BROKERS", "broker-1:9092, broker-2:9092,")
	t.Setenv("KAFKA_TOPIC", "billing")

	got, err := kafka.DefaultConfig()
	if err != nil {
		t.Fatalf("DefaultConfig() error = %v, want nil", err)
	}

	want := kafka.Config{
		Brokers:         []string{"broker-1:9092", "broker-2:9092"},
		Topic:           "billing",
		RetryTopic:      "billing.retry",
		DeadLetterTopic: "billing.dlq",
		GroupID:         "billing-worker",
		ClientID:        "billing-worker",
		MaxInFlight:     8,
		CommitInterval:  time.Second,
		SettleTimeout:   10 * time.Second,
		ReconnectDelay:  5 * time.Second,
		MaxRetryDelay:   30 * time.Second,
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("DefaultConfig() mismatch (-want +got):\n%s", diff)
	}

	if err := got.Validate(); err != nil {
		t.Errorf("Validate() of the defaults error = %v, want nil", err)
	}
}

func TestDefaultConfigOverrides(t *testing.T) {
	t.Setenv("SERVICE_NAME", "billing-worker")
	t.Setenv("WORKER_CONCURRENCY", "8")
	t.Setenv("WORKER_SETTLE_TIMEOUT", "3s")
	t.Setenv("KAFKA_BROKERS", "broker-1:9093")
	t.Setenv("KAFKA_TOPIC", "billing")
	t.Setenv("KAFKA_RETRY_TOPIC", "billing-again")
	t.Setenv("KAFKA_DLQ_TOPIC", "billing-failed")
	t.Setenv("KAFKA_GROUP_ID", "billing-group")
	t.Setenv("KAFKA_MAX_IN_FLIGHT", "2")
	t.Setenv("KAFKA_COMMIT_INTERVAL", "250ms")
	t.Setenv("KAFKA_RECONNECT_DELAY", "2s")
	t.Setenv("RETRY_MAX_DELAY", "1m")
	t.Setenv("KAFKA_AUTO_CREATE_TOPICS", "true")
	t.Setenv("KAFKA_TLS", "true")
	t.Setenv("KAFKA_SASL_MECHANISM", "scram-sha-512")
	t.Setenv("KAFKA_SASL_USERNAME", "billing")
	t.Setenv("KAFKA_SASL_PASSWORD", secret)

	got, err := kafka.DefaultConfig()
	if err != nil {
		t.Fatalf("DefaultConfig() error = %v, want nil", err)
	}

	want := kafka.Config{
		Brokers:          []string{"broker-1:9093"},
		Topic:            "billing",
		RetryTopic:       "billing-again",
		DeadLetterTopic:  "billing-failed",
		GroupID:          "billing-group",
		ClientID:         "billing-worker",
		MaxInFlight:      2,
		CommitInterval:   250 * time.Millisecond,
		SettleTimeout:    3 * time.Second,
		ReconnectDelay:   2 * time.Second,
		MaxRetryDelay:    time.Minute,
		AutoCreateTopics: true,
		TLS:              true,
		SASLMechanism:    "SCRAM-SHA-512",
		SASLUsername:     "billing",
		SASLPassword:     secret,
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("DefaultConfig() mismatch (-want +got):\n%s", diff)
	}

	if logged := got.LogValue().String(); strings.Contains(logged, secret) || strings.Contains(logged, "broker-1") {
		t.Errorf("LogValue() = %s, want no credential and no broker address", logged)
	}
}

func TestDefaultConfigRejectsMalformedValues(t *testing.T) {
	tests := []struct {
		name  string
		key   string
		value string
	}{
		{name: "max_in_flight", key: "KAFKA_MAX_IN_FLIGHT", value: "many"},
		{name: "commit_interval", key: "KAFKA_COMMIT_INTERVAL", value: "soon"},
		{name: "reconnect_delay", key: "KAFKA_RECONNECT_DELAY", value: "5"},
		{name: "auto_create_topics", key: "KAFKA_AUTO_CREATE_TOPICS", value: "maybe"},
		{name: "tls", key: "KAFKA_TLS", value: "maybe"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(tt.key, tt.value)

			if _, err := kafka.DefaultConfig(); err == nil {
				t.Errorf("DefaultConfig() with %s=%q = nil, want an error", tt.key, tt.value)
			}
		})
	}
}

func TestConstructorsValidate(t *testing.T) {
	invalid := validConfig()
	invalid.Topic = ""

	if _, err := kafka.NewSubscriber(invalid, quietLogger()); !errors.Is(err, kafka.ErrInvalidConfig) {
		t.Errorf("NewSubscriber(invalid config) error = %v, want %v", err, kafka.ErrInvalidConfig)
	}

	if _, err := kafka.NewSubscriber(validConfig(), nil); !errors.Is(err, kafka.ErrInvalidConfig) {
		t.Errorf("NewSubscriber(nil logger) error = %v, want %v", err, kafka.ErrInvalidConfig)
	}

	if _, err := kafka.NewPublisher(invalid); !errors.Is(err, kafka.ErrInvalidConfig) {
		t.Errorf("NewPublisher(invalid config) error = %v, want %v", err, kafka.ErrInvalidConfig)
	}
}

func setSASL(cfg *kafka.Config, mechanism string, useTLS bool) {
	cfg.TLS = useTLS
	cfg.SASLMechanism = mechanism
	cfg.SASLUsername = "worker"
	cfg.SASLPassword = secret
}
