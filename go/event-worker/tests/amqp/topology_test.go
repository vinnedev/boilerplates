package amqp_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	amqp091 "github.com/rabbitmq/amqp091-go"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
	"github.com/vinnedev/boilerplates/go/event-worker/services/broker/amqp"
)

func TestPassivePreflightRequiresExistingQueues(t *testing.T) {
	requireBroker(t)

	cfg := testConfig(t, brokerAddress)
	cfg.DeclareTopology = false

	verifier, err := amqp.NewSubscriber(cfg, quietLogger())
	if err != nil {
		t.Fatalf("NewSubscriber() error = %v, want nil", err)
	}

	t.Cleanup(func() { _ = verifier.Close() })

	if err := verifier.Ping(t.Context()); err == nil {
		t.Fatal("Ping() with missing queues = nil, want an error")
	}

	declaring := cfg
	declaring.DeclareTopology = true

	owner, _ := newPair(t, declaring)

	if err := owner.Ping(t.Context()); err != nil {
		t.Fatalf("Ping() while declaring the topology error = %v, want nil", err)
	}

	if err := verifier.Ping(t.Context()); err != nil {
		t.Errorf("Ping() after the queues exist error = %v, want nil", err)
	}
}

func TestDeadLetterQueueReceivesReason(t *testing.T) {
	requireBroker(t)

	cfg := testConfig(t, brokerAddress)
	subscriber, publisher := newPair(t, cfg)

	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	deliveries := make(chan broker.Delivery)
	finished := make(chan error, 1)

	go func() {
		finished <- subscriber.Subscribe(ctx, deliveries)
	}()

	t.Cleanup(func() {
		cancel()

		if err := <-finished; err != nil {
			t.Errorf("Subscribe() error = %v, want nil", err)
		}
	})

	if err := publisher.Publish(t.Context(), broker.Message{ID: "message-1", Body: []byte(`{"n":1}`)}); err != nil {
		t.Fatalf("Publish() error = %v, want nil", err)
	}

	var received broker.Delivery

	select {
	case received = <-deliveries:
	case <-time.After(15 * time.Second):
		t.Fatal("no delivery within 15s")
	}

	if err := received.DeadLetter(t.Context(), "invalid item: id is required"); err != nil {
		t.Fatalf("DeadLetter() error = %v, want nil", err)
	}

	connection, err := amqp091.Dial(cfg.URL)
	if err != nil {
		t.Fatalf("dial broker: %v", err)
	}

	t.Cleanup(func() { _ = connection.Close() })

	channel, err := connection.Channel()
	if err != nil {
		t.Fatalf("open channel: %v", err)
	}

	dead, found, err := channel.Get(cfg.DeadLetterQueue(), true)
	if err != nil || !found {
		t.Fatalf("Get(%q) = found %t, error %v, want one message", cfg.DeadLetterQueue(), found, err)
	}

	if got, want := dead.Headers["x-dead-letter-reason"], "invalid item: id is required"; got != want {
		t.Errorf("x-dead-letter-reason = %v, want %q", got, want)
	}

	if got := dead.Headers["x-original-queue"]; got != cfg.Queue {
		t.Errorf("x-original-queue = %v, want %q", got, cfg.Queue)
	}

	if got, want := string(dead.Body), `{"n":1}`; got != want {
		t.Errorf("dead letter body = %s, want %s", got, want)
	}

	if got := dead.MessageId; got != "message-1" {
		t.Errorf("dead letter message id = %q, want %q", got, "message-1")
	}
}

func TestConfigValidate(t *testing.T) {
	valid := testConfig(t, "localhost:5672")

	tests := []struct {
		name   string
		mutate func(*amqp.Config)
		wantOK bool
	}{
		{name: "valid", mutate: func(*amqp.Config) {}, wantOK: true},
		{name: "missing_url", mutate: func(c *amqp.Config) { c.URL = "" }},
		{name: "malformed_url", mutate: func(c *amqp.Config) { c.URL = "amqp://worker:secret%zz@broker.internal:5672/" }},
		{name: "missing_queue", mutate: func(c *amqp.Config) { c.Queue = "" }},
		{name: "zero_prefetch", mutate: func(c *amqp.Config) { c.Prefetch = 0 }},
		{name: "zero_connect_timeout", mutate: func(c *amqp.Config) { c.ConnectTimeout = 0 }},
		{name: "unknown_exchange_type", mutate: func(c *amqp.Config) { c.Exchange = "events"; c.ExchangeType = "broadcast" }},
		{name: "exchange_with_known_type", mutate: func(c *amqp.Config) { c.Exchange = "events" }, wantOK: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := valid
			tt.mutate(&cfg)

			if err := cfg.Validate(); (err == nil) != tt.wantOK {
				t.Errorf("Validate() error = %v, want ok = %t", err, tt.wantOK)
			}
		})
	}
}

func TestRetryKeepsMessageWhenRetryQueueIsMissing(t *testing.T) {
	requireBroker(t)

	cfg := testConfig(t, brokerAddress)
	subscriber, publisher := newPair(t, cfg)

	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	deliveries := make(chan broker.Delivery)
	finished := make(chan error, 1)

	go func() {
		finished <- subscriber.Subscribe(ctx, deliveries)
	}()

	t.Cleanup(func() {
		cancel()

		if err := <-finished; err != nil {
			t.Errorf("Subscribe() error = %v, want nil", err)
		}
	})

	body := []byte(`{"n":1}`)

	if err := publisher.Publish(t.Context(), broker.Message{ID: "message-1", Body: body}); err != nil {
		t.Fatalf("Publish() error = %v, want nil", err)
	}

	var received broker.Delivery

	select {
	case received = <-deliveries:
	case <-time.After(15 * time.Second):
		t.Fatal("no delivery within 15s")
	}

	connection, err := amqp091.Dial(cfg.URL)
	if err != nil {
		t.Fatalf("dial broker: %v", err)
	}

	t.Cleanup(func() { _ = connection.Close() })

	channel, err := connection.Channel()
	if err != nil {
		t.Fatalf("open channel: %v", err)
	}

	if _, err = channel.QueueDelete(cfg.RetryQueue(), false, false, false); err != nil {
		t.Fatalf("QueueDelete(%q) error = %v, want nil", cfg.RetryQueue(), err)
	}

	if err = received.Retry(t.Context(), 50*time.Millisecond); !errors.Is(err, amqp.ErrUnroutable) {
		t.Fatalf("Retry() without a retry queue error = %v, want %v", err, amqp.ErrUnroutable)
	}

	awaitBody(t, deliveries, body)
}

func TestPublishFailsWhenNoQueueIsBound(t *testing.T) {
	requireBroker(t)

	cfg := testConfig(t, brokerAddress)
	cfg.Exchange = cfg.Queue + ".exchange"

	_, publisher := newPair(t, cfg)

	err := publisher.Publish(t.Context(), broker.Message{ID: "message-1", Key: "unbound.key", Body: []byte(`{"n":1}`)})
	if !errors.Is(err, amqp.ErrUnroutable) {
		t.Fatalf("Publish() with an unbound key error = %v, want %v", err, amqp.ErrUnroutable)
	}

	if err = publisher.Publish(t.Context(), broker.Message{ID: "message-2", Body: []byte(`{"n":2}`)}); err != nil {
		t.Errorf("Publish() with the bound key error = %v, want nil", err)
	}
}

func TestConfigValidateDoesNotEchoTheURL(t *testing.T) {
	cfg := testConfig(t, "localhost:5672")
	cfg.URL = "amqp://worker:secret%zz@broker.internal:5672/"

	err := cfg.Validate()
	if !errors.Is(err, amqp.ErrInvalidConfig) {
		t.Fatalf("Validate() error = %v, want %v", err, amqp.ErrInvalidConfig)
	}

	if strings.Contains(err.Error(), "secret") {
		t.Errorf("Validate() error = %q, want it without the password", err)
	}
}

func TestDeadLetterDropsRoutingHeaders(t *testing.T) {
	requireBroker(t)

	cfg := testConfig(t, brokerAddress)
	subscriber, _ := newPair(t, cfg)

	if err := subscriber.Ping(t.Context()); err != nil {
		t.Fatalf("Ping() error = %v, want nil", err)
	}

	connection, err := amqp091.Dial(cfg.URL)
	if err != nil {
		t.Fatalf("dial broker: %v", err)
	}

	t.Cleanup(func() { _ = connection.Close() })

	channel, err := connection.Channel()
	if err != nil {
		t.Fatalf("open channel: %v", err)
	}

	victim := cfg.Queue + ".victim"

	if _, err = channel.QueueDeclare(victim, true, false, false, false, nil); err != nil {
		t.Fatalf("QueueDeclare(%q) error = %v, want nil", victim, err)
	}

	t.Cleanup(func() { _, _ = channel.QueueDelete(victim, false, false, false) })

	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	deliveries := make(chan broker.Delivery)
	finished := make(chan error, 1)

	go func() {
		finished <- subscriber.Subscribe(ctx, deliveries)
	}()

	t.Cleanup(func() {
		cancel()

		if subscribeErr := <-finished; subscribeErr != nil {
			t.Errorf("Subscribe() error = %v, want nil", subscribeErr)
		}
	})

	err = channel.PublishWithContext(t.Context(), "", cfg.Queue, false, false, amqp091.Publishing{
		Headers: amqp091.Table{"CC": []any{victim}, "BCC": []any{victim}, "traceparent": "00-abc-def-01"},
		Body:    []byte(`{"n":1}`),
	})
	if err != nil {
		t.Fatalf("publish error = %v, want nil", err)
	}

	var received broker.Delivery

	select {
	case received = <-deliveries:
	case <-time.After(15 * time.Second):
		t.Fatal("no delivery within 15s")
	}

	if _, err = channel.QueuePurge(victim, false); err != nil {
		t.Fatalf("QueuePurge(%q) error = %v, want nil", victim, err)
	}

	if err = received.DeadLetter(t.Context(), "invalid"); err != nil {
		t.Fatalf("DeadLetter() error = %v, want nil", err)
	}

	dead, found, err := channel.Get(cfg.DeadLetterQueue(), true)
	if err != nil || !found {
		t.Fatalf("Get(%q) = found %t, error %v, want one message", cfg.DeadLetterQueue(), found, err)
	}

	if _, present := dead.Headers["CC"]; present {
		t.Error("dead letter carries header CC, want it dropped")
	}

	if _, copied, getErr := channel.Get(victim, true); getErr != nil || copied {
		t.Errorf("Get(%q) = found %t, error %v, want no copy routed by CC", victim, copied, getErr)
	}

	if got, want := dead.Headers["traceparent"], "00-abc-def-01"; got != want {
		t.Errorf("traceparent = %v, want %q", got, want)
	}
}
