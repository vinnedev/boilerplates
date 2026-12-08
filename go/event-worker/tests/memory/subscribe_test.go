package memory_test

import (
	"context"
	"testing"
	"time"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
	"github.com/vinnedev/boilerplates/go/event-worker/services/broker/memory"
)

func TestSubscribeReturnsOnCancelWithFullQueue(t *testing.T) {
	source := memory.New(1)

	t.Cleanup(func() { _ = source.Close() })

	ctx, cancel := context.WithCancel(t.Context())
	finished := make(chan error, 1)

	go func() {
		finished <- source.Subscribe(ctx, make(chan broker.Delivery))
	}()

	for _, body := range []string{"first", "second"} {
		if err := source.Publish(t.Context(), broker.Message{Body: []byte(body)}); err != nil {
			t.Fatalf("Publish(%s) error = %v, want nil", body, err)
		}
	}

	cancel()

	select {
	case err := <-finished:
		if err != nil {
			t.Errorf("Subscribe() error = %v, want nil", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Subscribe() still blocked 2s after cancel")
	}
}
