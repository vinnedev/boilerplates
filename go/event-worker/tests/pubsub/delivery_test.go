package pubsub_test

import (
	"context"
	"testing"
	"time"

	pubsubv2 "cloud.google.com/go/pubsub/v2"
	"github.com/google/go-cmp/cmp"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
	"github.com/vinnedev/boilerplates/go/event-worker/services/broker/pubsub"
)

func TestDeadLetterPublishesReasonAndAcksOriginal(t *testing.T) {
	requireEmulator(t)

	provisioned := provision(t)
	subscriber, publisher := newPair(t, provisioned.config)
	running := startSubscribe(t, subscriber)

	publish(t, publisher, `{"n":1}`)

	original := running.next(t)

	const reason = "invalid item: id is required"

	if err := original.DeadLetter(t.Context(), reason); err != nil {
		t.Fatalf("DeadLetter() error = %v, want nil", err)
	}

	dead := receiveOne(t, provisioned.deadLetterSubscriber)

	if got, want := string(dead.Data), `{"n":1}`; got != want {
		t.Errorf("dead letter body = %s, want %s", got, want)
	}

	want := map[string]string{
		"dead_letter_reason":    reason,
		"original_subscription": provisioned.config.Subscription,
		"original_message_id":   original.Message().ID,
	}

	got := map[string]string{
		"dead_letter_reason":    dead.Attributes["dead_letter_reason"],
		"original_subscription": dead.Attributes["original_subscription"],
		"original_message_id":   dead.Attributes["original_message_id"],
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("dead letter attributes mismatch (-want +got):\n%s", diff)
	}

	if _, err := time.Parse(time.RFC3339Nano, dead.Attributes["failed_at"]); err != nil {
		t.Errorf("dead letter failed_at = %q, want RFC 3339: %v", dead.Attributes["failed_at"], err)
	}

	publish(t, publisher, `{"n":2}`)

	next := running.next(t)
	if got, want := string(next.Message().Body), `{"n":2}`; got != want {
		t.Errorf("delivery after DeadLetter() has body %s, want %s", got, want)
	}

	if err := next.Ack(t.Context()); err != nil {
		t.Errorf("Ack() error = %v, want nil", err)
	}

	running.none(t, 2*time.Second)
}

func TestAttemptComesFromDeliveryAttempt(t *testing.T) {
	requireEmulator(t)

	subscriber, publisher := newPair(t, provision(t).config)
	running := startSubscribe(t, subscriber)

	publish(t, publisher, `{"n":1}`)

	var attempts []int

	for range 3 {
		received := running.next(t)
		attempts = append(attempts, received.Message().Attempt)

		if err := received.Retry(t.Context(), 0); err != nil {
			t.Fatalf("Retry() error = %v, want nil", err)
		}
	}

	if diff := cmp.Diff([]int{1, 2, 3}, attempts); diff != "" {
		t.Errorf("Attempt per delivery mismatch (-want +got):\n%s", diff)
	}

	last := running.next(t)
	if err := last.Ack(t.Context()); err != nil {
		t.Errorf("Ack() error = %v, want nil", err)
	}
}

func TestRetryDelayComesFromSubscriptionPolicy(t *testing.T) {
	requireEmulator(t)

	subscriber, publisher := newPair(t, provision(t).config)
	running := startSubscribe(t, subscriber)

	publish(t, publisher, `{"n":1}`)

	first := running.next(t)

	if err := first.Retry(t.Context(), time.Hour); err != nil {
		t.Fatalf("Retry(1h) error = %v, want nil", err)
	}

	second := running.next(t)
	nacked := time.Now()

	if err := second.Retry(t.Context(), 0); err != nil {
		t.Fatalf("Retry(0) error = %v, want nil", err)
	}

	third := running.next(t)
	elapsed := time.Since(nacked)

	if got := third.Message().Attempt; got != 3 {
		t.Errorf("third delivery Attempt = %d, want 3", got)
	}

	if elapsed < minimumBackoff {
		t.Errorf("third delivery arrived after %v, want at least the subscription minimum backoff %v", elapsed, minimumBackoff)
	}

	if err := third.Ack(t.Context()); err != nil {
		t.Errorf("Ack() error = %v, want nil", err)
	}
}

func TestFlowControlBoundsOutstandingMessages(t *testing.T) {
	requireEmulator(t)

	const limit = 2

	cfg := provision(t).config
	cfg.MaxOutstandingMessages = limit

	subscriber, publisher := newPair(t, cfg)
	running := startSubscribe(t, subscriber)

	for _, body := range []string{`{"n":1}`, `{"n":2}`, `{"n":3}`, `{"n":4}`, `{"n":5}`} {
		publish(t, publisher, body)
	}

	held := []broker.Delivery{running.next(t), running.next(t)}

	running.none(t, 2*time.Second)

	if err := held[0].Ack(t.Context()); err != nil {
		t.Fatalf("Ack() error = %v, want nil", err)
	}

	held = append(held[1:], running.next(t))

	running.none(t, time.Second)

	for _, outstanding := range held {
		if err := outstanding.Ack(t.Context()); err != nil {
			t.Errorf("Ack() error = %v, want nil", err)
		}
	}

	for range 2 {
		if err := running.next(t).Ack(t.Context()); err != nil {
			t.Errorf("Ack() error = %v, want nil", err)
		}
	}
}

func TestCloseReleasesUnsettledDeliveries(t *testing.T) {
	requireEmulator(t)

	cfg := provision(t).config

	first, err := pubsub.NewSubscriber(t.Context(), cfg, quietLogger())
	if err != nil {
		t.Fatalf("NewSubscriber() error = %v, want nil", err)
	}

	second, publisher := newPair(t, cfg)
	running := startSubscribe(t, first)

	publish(t, publisher, `{"n":1}`)

	unsettled := running.next(t)
	running.stop(t)

	if err := first.Close(); err != nil {
		t.Fatalf("Close() error = %v, want nil", err)
	}

	if err := unsettled.Ack(t.Context()); err == nil {
		t.Error("Ack() after Close() released the delivery = nil, want an error")
	}

	redelivered := startSubscribe(t, second).next(t)
	if got, want := string(redelivered.Message().Body), `{"n":1}`; got != want {
		t.Errorf("redelivery after Close() has body %s, want %s", got, want)
	}

	if err := redelivered.Ack(t.Context()); err != nil {
		t.Errorf("Ack() error = %v, want nil", err)
	}
}

func TestPing(t *testing.T) {
	requireEmulator(t)

	cfg := provision(t).config

	tests := []struct {
		name         string
		subscription string
		wantErr      bool
	}{
		{name: "existing_subscription", subscription: cfg.Subscription},
		{name: "missing_subscription", subscription: cfg.Subscription + "-missing", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			probed := cfg
			probed.Subscription = tt.subscription

			subscriber, err := pubsub.NewSubscriber(t.Context(), probed, quietLogger())
			if err != nil {
				t.Fatalf("NewSubscriber() error = %v, want nil", err)
			}

			t.Cleanup(func() { _ = subscriber.Close() })

			if err := subscriber.Ping(t.Context()); (err != nil) != tt.wantErr {
				t.Errorf("Ping() error = %v, want error %t", err, tt.wantErr)
			}
		})
	}
}

func receiveOne(t *testing.T, subscription string) *pubsubv2.Message {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), deliveryTimeout)
	defer cancel()

	received := make(chan *pubsubv2.Message, 1)

	err := adminClient(t).Subscriber(subscription).Receive(ctx, func(_ context.Context, message *pubsubv2.Message) {
		message.Ack()

		select {
		case received <- message:
		default:
		}

		cancel()
	})
	if err != nil {
		t.Fatalf("Receive(%s) error = %v, want nil", subscription, err)
	}

	select {
	case message := <-received:
		return message
	default:
		t.Fatalf("no message on %s within %v", subscription, deliveryTimeout)

		return nil
	}
}
