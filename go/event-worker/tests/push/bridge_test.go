package push_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
	"github.com/vinnedev/boilerplates/go/event-worker/services/broker/push"
)

const token = "contract-suite-token-with-32-chars!!"

func testConfig() push.Config {
	return push.Config{
		Path:         "/internal/events",
		BearerToken:  token,
		MaxBodyBytes: 1024,
		WaitTimeout:  200 * time.Millisecond,
	}
}

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newSubscriber(t *testing.T, cfg push.Config) (*push.Subscriber, *httptest.Server) {
	t.Helper()

	subscriber, err := push.NewSubscriber(cfg, quietLogger())
	if err != nil {
		t.Fatalf("NewSubscriber() error = %v, want nil", err)
	}

	mux := http.NewServeMux()
	mux.Handle("POST "+subscriber.Path(), subscriber)

	server := httptest.NewServer(mux)

	t.Cleanup(server.Close)

	return subscriber, server
}

type bridge struct {
	url    string
	client *http.Client
	ctx    context.Context
	group  sync.WaitGroup
}

func newBridge(t *testing.T, server *httptest.Server, path string) *bridge {
	t.Helper()

	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	relay := &bridge{url: server.URL + path, client: server.Client(), ctx: ctx}

	t.Cleanup(func() {
		cancel()
		relay.group.Wait()
	})

	return relay
}

func (b *bridge) Publish(_ context.Context, message broker.Message) error {
	b.group.Go(func() { b.deliver(message, 1) })

	return nil
}

func (b *bridge) deliver(message broker.Message, attempt int) {
	for {
		status, retryAfter, err := b.post(message, attempt)
		if err != nil || status != http.StatusServiceUnavailable {
			return
		}

		select {
		case <-b.ctx.Done():
			return
		case <-time.After(retryAfter):
		}

		attempt++
	}
}

func (b *bridge) post(message broker.Message, attempt int) (int, time.Duration, error) {
	request, err := http.NewRequestWithContext(b.ctx, http.MethodPost, b.url, bytes.NewReader(message.Body))
	if err != nil {
		return 0, 0, fmt.Errorf("build request: %w", err)
	}

	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(push.HeaderAttempt, strconv.Itoa(attempt))

	for name, value := range message.Headers {
		request.Header.Set(name, value)
	}

	response, err := b.client.Do(request)
	if err != nil {
		return 0, 0, fmt.Errorf("post message: %w", err)
	}

	defer func() { _ = response.Body.Close() }()

	seconds, err := strconv.Atoi(response.Header.Get("Retry-After"))
	if err != nil {
		seconds = 0
	}

	return response.StatusCode, time.Duration(seconds) * time.Second, nil
}
