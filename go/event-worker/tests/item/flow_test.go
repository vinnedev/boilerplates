package item_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
	"github.com/vinnedev/boilerplates/go/event-worker/services/broker/memory"
	"github.com/vinnedev/boilerplates/go/event-worker/services/item"
	"github.com/vinnedev/boilerplates/go/event-worker/tests/testdatabase"
)

func TestSyncFlow(t *testing.T) {
	pool := testdatabase.Start(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	repository := item.NewPostgresRepository(pool)
	service := item.NewService(repository, logger)
	queue := memory.New(4)

	router := broker.NewRouter(map[string]broker.Route{
		item.MessageTypeSynced: broker.JSONRoute(service.Sync),
	})

	cfg := broker.WorkerConfig{
		Concurrency:    2,
		HandlerTimeout: 5 * time.Second,
		SettleTimeout:  time.Second,
		Retry:          broker.RetryPolicy{MaxAttempts: 2, BaseDelay: time.Millisecond, MaxDelay: time.Millisecond},
	}

	worker, err := broker.NewWorker(queue, router.Handle, cfg, logger, item.IsPermanent)
	if err != nil {
		t.Fatalf("NewWorker() error = %v, want nil", err)
	}

	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	finished := make(chan error, 1)

	go func() {
		finished <- worker.Run(ctx)
	}()

	t.Cleanup(cancel)

	valid, err := broker.Encode(item.MessageTypeSynced, item.SyncMessage{ID: "sku-1", Name: "Mug", PriceCents: 4990, UpdatedAt: updatedAt})
	if err != nil {
		t.Fatalf("Encode() error = %v, want nil", err)
	}

	invalid, err := broker.Encode(item.MessageTypeSynced, item.SyncMessage{ID: "sku-2", UpdatedAt: updatedAt})
	if err != nil {
		t.Fatalf("Encode() error = %v, want nil", err)
	}

	for _, body := range [][]byte{valid, valid, invalid} {
		if err = queue.Publish(t.Context(), broker.Message{Body: body}); err != nil {
			t.Fatalf("Publish() error = %v, want nil", err)
		}
	}

	deadline := time.Now().Add(10 * time.Second)

	for len(queue.Acked())+len(queue.DeadLetters()) < 3 {
		if time.Now().After(deadline) {
			t.Fatalf("settled %d acked and %d dead letters, want 3 in total", len(queue.Acked()), len(queue.DeadLetters()))
		}

		time.Sleep(5 * time.Millisecond)
	}

	cancel()

	if err = <-finished; err != nil {
		t.Errorf("Run() error = %v, want nil", err)
	}

	if got := len(queue.Acked()); got != 2 {
		t.Errorf("acked = %d, want 2 (first delivery and its duplicate)", got)
	}

	if got := len(queue.DeadLetters()); got != 1 {
		t.Errorf("dead letters = %d, want 1 (invalid payload)", got)
	}

	stored, err := repository.FindByID(t.Context(), "sku-1")
	if err != nil {
		t.Fatalf("FindByID() error = %v, want nil", err)
	}

	want := item.Item{ID: "sku-1", Name: "Mug", PriceCents: 4990, UpdatedAt: updatedAt}
	if diff := cmp.Diff(want, stored); diff != "" {
		t.Errorf("stored item mismatch (-want +got):\n%s", diff)
	}

	if _, err := repository.FindByID(t.Context(), "sku-2"); !errors.Is(err, item.ErrItemNotFound) {
		t.Errorf("FindByID() of the rejected item error = %v, want %v", err, item.ErrItemNotFound)
	}
}
