package memory_test

import (
	"testing"
	"time"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
	"github.com/vinnedev/boilerplates/go/event-worker/services/broker/memory"
	"github.com/vinnedev/boilerplates/go/event-worker/tests/testbroker"
)

func TestContract(t *testing.T) {
	testbroker.Run(t, testbroker.Suite{
		RetryDelay: 20 * time.Millisecond,
		Timeout:    2 * time.Second,
		New: func(t *testing.T) (broker.Subscriber, broker.Publisher) {
			queue := memory.New(8)

			t.Cleanup(func() { _ = queue.Close() })

			return queue, queue
		},
	})
}

func TestPublishAfterClose(t *testing.T) {
	queue := memory.New(1)

	if err := queue.Close(); err != nil {
		t.Fatalf("Close() error = %v, want nil", err)
	}

	if err := queue.Ping(t.Context()); err == nil {
		t.Error("Ping() after Close() = nil, want an error")
	}
}
