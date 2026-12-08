package testbroker

import (
	"bytes"
	"context"
	"sync"
	"testing"
	"time"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
)

const defaultTimeout = 15 * time.Second

type Factory func(t *testing.T) (broker.Subscriber, broker.Publisher)

type Suite struct {
	New        Factory
	RetryDelay time.Duration
	Timeout    time.Duration
}

func Run(t *testing.T, suite Suite) {
	t.Helper()

	if suite.Timeout <= 0 {
		suite.Timeout = defaultTimeout
	}

	cases := []struct {
		name string
		run  func(t *testing.T, suite Suite)
	}{
		{name: "ack_removes_message", run: testAck},
		{name: "retry_redelivers_with_next_attempt", run: testRetry},
		{name: "dead_letter_removes_message", run: testDeadLetter},
		{name: "subscribe_returns_on_cancel", run: testCancel},
		{name: "settle_after_subscribe_returns", run: testSettleAfterReturn},
		{name: "body_and_headers_round_trip", run: testRoundTrip},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) { tt.run(t, suite) })
	}
}

func testAck(t *testing.T, suite Suite) {
	subscriber, publisher := suite.New(t)
	stream := subscribe(t, subscriber, suite.Timeout)

	publish(t, publisher, broker.Message{Body: []byte(`{"n":1}`)})

	first := stream.next(t)
	if err := first.Ack(t.Context()); err != nil {
		t.Fatalf("Ack() error = %v, want nil", err)
	}

	publish(t, publisher, broker.Message{Body: []byte(`{"n":2}`)})

	second := stream.next(t)
	if got, want := second.Message().Body, []byte(`{"n":2}`); !bytes.Equal(got, want) {
		t.Errorf("delivery after Ack() has body %s, want %s", got, want)
	}

	if err := second.Ack(t.Context()); err != nil {
		t.Errorf("Ack() error = %v, want nil", err)
	}
}

func testRetry(t *testing.T, suite Suite) {
	subscriber, publisher := suite.New(t)
	stream := subscribe(t, subscriber, suite.Timeout+suite.RetryDelay)
	body := []byte(`{"n":1}`)

	publish(t, publisher, broker.Message{Body: body})

	first := stream.next(t)
	if got := first.Message().Attempt; got != 1 {
		t.Errorf("first delivery Attempt = %d, want 1", got)
	}

	retried := time.Now()

	if err := first.Retry(t.Context(), suite.RetryDelay); err != nil {
		t.Fatalf("Retry() error = %v, want nil", err)
	}

	second := stream.next(t)
	elapsed := time.Since(retried)

	if got := second.Message().Attempt; got != 2 {
		t.Errorf("redelivery Attempt = %d, want 2", got)
	}

	if got := second.Message().Body; !bytes.Equal(got, body) {
		t.Errorf("redelivery body = %s, want %s", got, body)
	}

	if elapsed < suite.RetryDelay {
		t.Errorf("redelivery arrived after %v, want at least %v", elapsed, suite.RetryDelay)
	}

	if err := second.Ack(t.Context()); err != nil {
		t.Errorf("Ack() error = %v, want nil", err)
	}
}

func testDeadLetter(t *testing.T, suite Suite) {
	subscriber, publisher := suite.New(t)
	stream := subscribe(t, subscriber, suite.Timeout)

	publish(t, publisher, broker.Message{Body: []byte(`{"n":1}`)})

	first := stream.next(t)
	if err := first.DeadLetter(t.Context(), "contract"); err != nil {
		t.Fatalf("DeadLetter() error = %v, want nil", err)
	}

	publish(t, publisher, broker.Message{Body: []byte(`{"n":2}`)})

	second := stream.next(t)
	if got, want := second.Message().Body, []byte(`{"n":2}`); !bytes.Equal(got, want) {
		t.Errorf("delivery after DeadLetter() has body %s, want %s", got, want)
	}

	if err := second.Ack(t.Context()); err != nil {
		t.Errorf("Ack() error = %v, want nil", err)
	}
}

func testCancel(t *testing.T, suite Suite) {
	subscriber, _ := suite.New(t)
	stream := subscribe(t, subscriber, suite.Timeout)

	if err := stream.stop(); err != nil {
		t.Errorf("Subscribe() after cancel = %v, want nil", err)
	}

	select {
	case _, open := <-stream.deliveries:
		if !open {
			t.Error("Subscribe() closed the deliveries channel, want it left open")
		}
	default:
	}
}

func testSettleAfterReturn(t *testing.T, suite Suite) {
	subscriber, publisher := suite.New(t)
	stream := subscribe(t, subscriber, suite.Timeout)

	publish(t, publisher, broker.Message{Body: []byte(`{"n":1}`)})

	inFlight := stream.next(t)

	if err := stream.stop(); err != nil {
		t.Fatalf("Subscribe() after cancel = %v, want nil", err)
	}

	if err := inFlight.Ack(context.WithoutCancel(t.Context())); err != nil {
		t.Errorf("Ack() after Subscribe() returned = %v, want nil", err)
	}
}

func testRoundTrip(t *testing.T, suite Suite) {
	subscriber, publisher := suite.New(t)
	stream := subscribe(t, subscriber, suite.Timeout)

	const trace = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"

	body := []byte(`{"type":"item.synced","data":{"name":"Café ☕"}}`)

	publish(t, publisher, broker.Message{Body: body, Headers: map[string]string{"traceparent": trace}})

	received := stream.next(t)

	if got := received.Message().Body; !bytes.Equal(got, body) {
		t.Errorf("round trip body = %s, want %s", got, body)
	}

	if got := received.Message().Headers["traceparent"]; got != trace {
		t.Errorf("round trip traceparent = %q, want %q", got, trace)
	}

	if err := received.Ack(t.Context()); err != nil {
		t.Errorf("Ack() error = %v, want nil", err)
	}
}

func publish(t *testing.T, publisher broker.Publisher, message broker.Message) {
	t.Helper()

	if err := publisher.Publish(t.Context(), message); err != nil {
		t.Fatalf("Publish() error = %v, want nil", err)
	}
}

type subscription struct {
	deliveries chan broker.Delivery
	finished   chan error
	cancel     context.CancelFunc
	timeout    time.Duration
	stopOnce   sync.Once
	stopErr    error
}

func subscribe(t *testing.T, subscriber broker.Subscriber, timeout time.Duration) *subscription {
	t.Helper()

	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))

	stream := &subscription{
		deliveries: make(chan broker.Delivery),
		finished:   make(chan error, 1),
		cancel:     cancel,
		timeout:    timeout,
	}

	go func() {
		stream.finished <- subscriber.Subscribe(ctx, stream.deliveries)
	}()

	t.Cleanup(func() { _ = stream.stop() })

	return stream
}

func (s *subscription) next(t *testing.T) broker.Delivery {
	t.Helper()

	select {
	case received := <-s.deliveries:
		return received
	case <-time.After(s.timeout):
		t.Fatalf("no delivery within %v", s.timeout)

		return nil
	}
}

func (s *subscription) stop() error {
	s.stopOnce.Do(func() {
		s.cancel()

		select {
		case s.stopErr = <-s.finished:
		case <-time.After(s.timeout):
			s.stopErr = context.DeadlineExceeded
		}
	})

	return s.stopErr
}
