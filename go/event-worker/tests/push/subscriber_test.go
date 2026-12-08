package push_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
	"github.com/vinnedev/boilerplates/go/event-worker/services/broker/push"
)

type settle func(ctx context.Context, delivery broker.Delivery) error

func serveDecisions(t *testing.T, subscriber *push.Subscriber, decide settle) {
	t.Helper()

	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	deliveries := make(chan broker.Delivery)
	finished := make(chan error, 1)
	settled := make(chan struct{})

	go func() {
		finished <- subscriber.Subscribe(ctx, deliveries)
	}()

	go func() {
		defer close(settled)

		for {
			select {
			case delivery := <-deliveries:
				_ = decide(ctx, delivery)
			case <-ctx.Done():
				return
			}
		}
	}()

	deadline := time.Now().Add(5 * time.Second)

	for !subscriber.Subscribed() {
		if time.Now().After(deadline) {
			t.Fatal("subscriber did not become ready within 5s")
		}

		time.Sleep(time.Millisecond)
	}

	t.Cleanup(func() {
		cancel()
		<-settled

		if err := <-finished; err != nil {
			t.Errorf("Subscribe() error = %v, want nil", err)
		}
	})
}

type reply struct {
	status int
	header http.Header
}

func send(t *testing.T, url string, mutate func(*http.Request)) reply {
	t.Helper()

	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url, strings.NewReader(`{"type":"item.synced","data":{}}`))
	if err != nil {
		t.Fatalf("build request: %v", err)
	}

	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	mutate(request)

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("post: %v", err)
	}

	defer func() { _ = response.Body.Close() }()

	return reply{status: response.StatusCode, header: response.Header}
}

func TestStatusPerDecision(t *testing.T) {
	tests := []struct {
		name           string
		decide         settle
		wantStatus     int
		wantRetryAfter string
	}{
		{
			name:       "ack",
			decide:     func(ctx context.Context, d broker.Delivery) error { return d.Ack(ctx) },
			wantStatus: http.StatusAccepted,
		},
		{
			name:           "retry_rounds_delay_up",
			decide:         func(ctx context.Context, d broker.Delivery) error { return d.Retry(ctx, 1500*time.Millisecond) },
			wantStatus:     http.StatusServiceUnavailable,
			wantRetryAfter: "2",
		},
		{
			name:       "dead_letter",
			decide:     func(ctx context.Context, d broker.Delivery) error { return d.DeadLetter(ctx, "invalid") },
			wantStatus: http.StatusUnprocessableEntity,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			subscriber, server := newSubscriber(t, testConfig())
			serveDecisions(t, subscriber, tt.decide)

			response := send(t, server.URL+subscriber.Path(), func(*http.Request) {})

			if response.status != tt.wantStatus {
				t.Errorf("status = %d, want %d", response.status, tt.wantStatus)
			}

			if got := response.header.Get("Retry-After"); got != tt.wantRetryAfter {
				t.Errorf("Retry-After = %q, want %q", got, tt.wantRetryAfter)
			}

			if got := response.header.Get("Cache-Control"); got != "no-store" {
				t.Errorf("Cache-Control = %q, want %q", got, "no-store")
			}
		})
	}
}

func TestRejectedBeforeTheWorker(t *testing.T) {
	tests := []struct {
		name       string
		mutate     func(*http.Request)
		wantStatus int
	}{
		{name: "missing_token", mutate: func(r *http.Request) { r.Header.Del("Authorization") }, wantStatus: http.StatusUnauthorized},
		{name: "wrong_token", mutate: func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+strings.Repeat("x", 36)) }, wantStatus: http.StatusUnauthorized},
		{name: "wrong_scheme", mutate: func(r *http.Request) { r.Header.Set("Authorization", "Basic "+token) }, wantStatus: http.StatusUnauthorized},
		{name: "wrong_media_type", mutate: func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }, wantStatus: http.StatusUnsupportedMediaType},
		{name: "query_string", mutate: func(r *http.Request) { r.URL.RawQuery = "debug=1" }, wantStatus: http.StatusBadRequest},
		{
			name: "body_too_large",
			mutate: func(r *http.Request) {
				r.Body = io.NopCloser(strings.NewReader(strings.Repeat("a", 2048)))
				r.ContentLength = 2048
			},
			wantStatus: http.StatusRequestEntityTooLarge,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			subscriber, server := newSubscriber(t, testConfig())

			var handled bool

			serveDecisions(t, subscriber, func(ctx context.Context, d broker.Delivery) error {
				handled = true

				return d.Ack(ctx)
			})

			response := send(t, server.URL+subscriber.Path(), tt.mutate)

			if response.status != tt.wantStatus {
				t.Errorf("status = %d, want %d", response.status, tt.wantStatus)
			}

			if handled {
				t.Error("request reached the worker, want it rejected before")
			}
		})
	}
}

func TestUnavailableWithoutSubscription(t *testing.T) {
	subscriber, server := newSubscriber(t, testConfig())

	if subscriber.Subscribed() {
		t.Error("Subscribed() before Subscribe() = true, want false")
	}

	if err := subscriber.Ping(t.Context()); err != nil {
		t.Errorf("Ping() before Subscribe() error = %v, want nil", err)
	}

	response := send(t, server.URL+subscriber.Path(), func(*http.Request) {})

	if response.status != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want %d", response.status, http.StatusServiceUnavailable)
	}

	if got := response.header.Get("Retry-After"); got != "1" {
		t.Errorf("Retry-After = %q, want %q", got, "1")
	}
}

func TestUnavailableWhenNoWorkerIsFree(t *testing.T) {
	cfg := testConfig()
	cfg.WaitTimeout = 30 * time.Millisecond

	subscriber, server := newSubscriber(t, cfg)

	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	finished := make(chan error, 1)

	go func() {
		finished <- subscriber.Subscribe(ctx, make(chan broker.Delivery))
	}()

	t.Cleanup(func() {
		cancel()

		if err := <-finished; err != nil {
			t.Errorf("Subscribe() error = %v, want nil", err)
		}
	})

	deadline := time.Now().Add(5 * time.Second)

	for !subscriber.Subscribed() {
		if time.Now().After(deadline) {
			t.Fatal("subscriber did not become ready within 5s")
		}

		time.Sleep(time.Millisecond)
	}

	response := send(t, server.URL+subscriber.Path(), func(*http.Request) {})

	if response.status != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want %d", response.status, http.StatusServiceUnavailable)
	}
}

func TestMessageMapping(t *testing.T) {
	subscriber, server := newSubscriber(t, testConfig())
	received := make(chan broker.Message, 1)

	serveDecisions(t, subscriber, func(ctx context.Context, d broker.Delivery) error {
		received <- d.Message()

		return d.Ack(ctx)
	})

	send(t, server.URL+subscriber.Path(), func(r *http.Request) {
		r.Header.Set(push.HeaderMessageID, "item:42")
		r.Header.Set(push.HeaderMessageKey, "tenant-7")
		r.Header.Set(push.HeaderAttempt, "3")
		r.Header.Set("traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
		r.Header.Set("X-Internal-Secret", "must not be forwarded")
	})

	message := <-received

	if message.ID != "item:42" || message.Key != "tenant-7" || message.Attempt != 3 {
		t.Errorf("message id, key, attempt = %q, %q, %d, want %q, %q, 3", message.ID, message.Key, message.Attempt, "item:42", "tenant-7")
	}

	if _, forwarded := message.Headers["X-Internal-Secret"]; forwarded || len(message.Headers) != 1 {
		t.Errorf("message headers = %v, want only traceparent", message.Headers)
	}
}

func TestConfigValidate(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*push.Config)
		wantOK bool
	}{
		{name: "valid", mutate: func(*push.Config) {}, wantOK: true},
		{name: "relative_path", mutate: func(c *push.Config) { c.Path = "events" }},
		{name: "pattern_in_path", mutate: func(c *push.Config) { c.Path = "/events/{id}" }},
		{name: "short_token", mutate: func(c *push.Config) { c.BearerToken = "short" }},
		{name: "zero_body_limit", mutate: func(c *push.Config) { c.MaxBodyBytes = 0 }},
		{name: "zero_wait", mutate: func(c *push.Config) { c.WaitTimeout = 0 }},
		{name: "wait_above_limit", mutate: func(c *push.Config) { c.WaitTimeout = time.Minute }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := testConfig()
			tt.mutate(&cfg)

			err := cfg.Validate()
			if (err == nil) != tt.wantOK {
				t.Errorf("Validate() error = %v, want ok = %t", err, tt.wantOK)
			}

			if err != nil && !errors.Is(err, push.ErrInvalidConfig) {
				t.Errorf("Validate() error = %v, want it to wrap %v", err, push.ErrInvalidConfig)
			}
		})
	}
}
