package broker_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
	"github.com/vinnedev/boilerplates/go/event-worker/services/broker/memory"
)

const waitLimit = 5 * time.Second

var errDomainPermanent = errors.New("domain permanent failure")

func isDomainPermanent(err error) bool {
	return errors.Is(err, errDomainPermanent)
}

type running struct {
	queue    *memory.Broker
	cancel   context.CancelFunc
	finished chan error
}

func start(t *testing.T, cfg broker.WorkerConfig, handler broker.Handler) *running {
	t.Helper()

	queue := memory.New(16)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	worker, err := broker.NewWorker(queue, handler, cfg, logger, isDomainPermanent)
	if err != nil {
		t.Fatalf("NewWorker() error = %v, want nil", err)
	}

	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	state := &running{queue: queue, cancel: cancel, finished: make(chan error, 1)}

	go func() {
		state.finished <- worker.Run(ctx)
	}()

	t.Cleanup(func() {
		cancel()

		_ = queue.Close()
	})

	return state
}

func (r *running) publish(t *testing.T) {
	t.Helper()

	if err := r.queue.Publish(t.Context(), broker.Message{Body: []byte(`{}`)}); err != nil {
		t.Fatalf("Publish() error = %v, want nil", err)
	}
}

func (r *running) stop(t *testing.T) {
	t.Helper()

	r.cancel()

	select {
	case err := <-r.finished:
		if err != nil {
			t.Errorf("Run() error = %v, want nil", err)
		}
	case <-time.After(waitLimit):
		t.Fatalf("Run() did not return within %v after cancel", waitLimit)
	}
}

func waitFor(t *testing.T, description string, condition func() bool) {
	t.Helper()

	deadline := time.Now().Add(waitLimit)

	for !condition() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out after %v waiting for %s", waitLimit, description)
		}

		time.Sleep(2 * time.Millisecond)
	}
}

func TestWorkerSettleDecision(t *testing.T) {
	tests := []struct {
		name            string
		handler         func(attempt int) error
		wantAcked       int
		wantDeadLetters int
		wantCalls       int32
		wantReason      string
	}{
		{
			name:      "ack_on_success",
			handler:   func(int) error { return nil },
			wantAcked: 1,
			wantCalls: 1,
		},
		{
			name:            "dead_letter_on_permanent_error",
			handler:         func(int) error { return broker.ErrInvalidPayload },
			wantDeadLetters: 1,
			wantCalls:       1,
			wantReason:      "invalid payload",
		},
		{
			name:            "dead_letter_on_classified_error",
			handler:         func(int) error { return errDomainPermanent },
			wantDeadLetters: 1,
			wantCalls:       1,
			wantReason:      "domain permanent failure",
		},
		{
			name: "retry_then_success",
			handler: func(attempt int) error {
				if attempt < 3 {
					return errors.New("database unavailable")
				}

				return nil
			},
			wantAcked: 1,
			wantCalls: 3,
		},
		{
			name:            "retries_exhausted",
			handler:         func(int) error { return errors.New("database unavailable") },
			wantDeadLetters: 1,
			wantCalls:       3,
			wantReason:      "retries exhausted: database unavailable",
		},
		{
			name:            "panic_is_retried_until_exhausted",
			handler:         func(int) error { panic("boom") },
			wantDeadLetters: 1,
			wantCalls:       3,
			wantReason:      "retries exhausted: handler panic: boom",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var calls atomic.Int32

			state := start(t, validWorkerConfig(), func(_ context.Context, message broker.Message) error {
				calls.Add(1)

				return tt.handler(message.Attempt)
			})

			state.publish(t)

			waitFor(t, "the message to settle", func() bool {
				return len(state.queue.Acked())+len(state.queue.DeadLetters()) == 1
			})

			state.stop(t)

			if got := len(state.queue.Acked()); got != tt.wantAcked {
				t.Errorf("acked = %d, want %d", got, tt.wantAcked)
			}

			deadLetters := state.queue.DeadLetters()
			if got := len(deadLetters); got != tt.wantDeadLetters {
				t.Fatalf("dead letters = %d, want %d", got, tt.wantDeadLetters)
			}

			if got := calls.Load(); got != tt.wantCalls {
				t.Errorf("handler calls = %d, want %d", got, tt.wantCalls)
			}

			if tt.wantDeadLetters == 1 && !strings.HasPrefix(deadLetters[0].Reason, tt.wantReason) {
				t.Errorf("dead letter reason = %q, want prefix %q", deadLetters[0].Reason, tt.wantReason)
			}
		})
	}
}

func TestWorkerHandlerTimeout(t *testing.T) {
	cfg := validWorkerConfig()
	cfg.HandlerTimeout = 20 * time.Millisecond
	cfg.Retry.MaxAttempts = 2

	state := start(t, cfg, func(ctx context.Context, _ broker.Message) error {
		<-ctx.Done()

		return ctx.Err()
	})

	state.publish(t)

	waitFor(t, "the message to be dead-lettered", func() bool { return len(state.queue.DeadLetters()) == 1 })
	state.stop(t)

	if got, want := state.queue.DeadLetters()[0].Message.Attempt, 2; got != want {
		t.Errorf("dead letter attempt = %d, want %d", got, want)
	}
}

func TestWorkerFinishesInFlightMessagesOnShutdown(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})

	state := start(t, validWorkerConfig(), func(ctx context.Context, _ broker.Message) error {
		close(started)
		<-release

		return ctx.Err()
	})

	state.publish(t)
	<-started
	state.cancel()

	select {
	case err := <-state.finished:
		t.Fatalf("Run() returned %v while a message was in flight, want it to wait", err)
	case <-time.After(50 * time.Millisecond):
	}

	close(release)
	state.stop(t)

	if got := len(state.queue.Acked()); got != 1 {
		t.Errorf("acked after shutdown = %d, want 1", got)
	}
}

func TestWorkerLimitsConcurrency(t *testing.T) {
	cfg := validWorkerConfig()
	cfg.Concurrency = 3

	var inFlight, peak atomic.Int32

	state := start(t, cfg, func(context.Context, broker.Message) error {
		current := inFlight.Add(1)
		defer inFlight.Add(-1)

		for {
			seen := peak.Load()
			if current <= seen || peak.CompareAndSwap(seen, current) {
				break
			}
		}

		time.Sleep(10 * time.Millisecond)

		return nil
	})

	for range 12 {
		state.publish(t)
	}

	waitFor(t, "every message to be acked", func() bool { return len(state.queue.Acked()) == 12 })
	state.stop(t)

	if got := peak.Load(); got > 3 {
		t.Errorf("peak concurrency = %d, want at most 3", got)
	}
}

func TestNewWorkerRejectsInvalidInput(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := func(context.Context, broker.Message) error { return nil }
	queue := memory.New(1)

	tests := []struct {
		name       string
		subscriber broker.Subscriber
		handler    broker.Handler
		logger     *slog.Logger
		cfg        broker.WorkerConfig
	}{
		{name: "nil_subscriber", handler: handler, logger: logger, cfg: validWorkerConfig()},
		{name: "nil_handler", subscriber: queue, logger: logger, cfg: validWorkerConfig()},
		{name: "nil_logger", subscriber: queue, handler: handler, cfg: validWorkerConfig()},
		{name: "invalid_config", subscriber: queue, handler: handler, logger: logger},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := broker.NewWorker(tt.subscriber, tt.handler, tt.cfg, tt.logger); !errors.Is(err, broker.ErrInvalidConfig) {
				t.Errorf("NewWorker() error = %v, want %v", err, broker.ErrInvalidConfig)
			}
		})
	}
}

type failingSubscriber struct{ err error }

func (f failingSubscriber) Subscribe(context.Context, chan<- broker.Delivery) error {
	return f.err
}

func TestWorkerReturnsSubscriberError(t *testing.T) {
	errFatal := errors.New("credentials rejected")
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := func(context.Context, broker.Message) error { return nil }

	worker, err := broker.NewWorker(failingSubscriber{err: errFatal}, handler, validWorkerConfig(), logger)
	if err != nil {
		t.Fatalf("NewWorker() error = %v, want nil", err)
	}

	if err := worker.Run(t.Context()); !errors.Is(err, errFatal) {
		t.Errorf("Run() error = %v, want %v", err, errFatal)
	}
}
