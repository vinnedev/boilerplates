package item_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/vinnedev/boilerplates/go/event-worker/services/item"
)

type fakeRepository struct {
	upsertErr error
	upserted  []item.Item
}

func (f *fakeRepository) Upsert(_ context.Context, value item.Item) error {
	f.upserted = append(f.upserted, value)

	return f.upsertErr
}

func (f *fakeRepository) FindByID(context.Context, string) (item.Item, error) {
	return item.Item{}, item.ErrItemNotFound
}

func TestServiceSync(t *testing.T) {
	errDatabase := errors.New("connection refused")
	valid := item.SyncMessage{ID: "sku-1", Name: "Mug", PriceCents: 4990, UpdatedAt: updatedAt}

	tests := []struct {
		name         string
		message      item.SyncMessage
		upsertErr    error
		wantErr      error
		wantUpserted []item.Item
	}{
		{
			name:         "success",
			message:      valid,
			wantUpserted: []item.Item{{ID: "sku-1", Name: "Mug", PriceCents: 4990, UpdatedAt: updatedAt}},
		},
		{
			name:         "stale_item_is_success",
			message:      valid,
			upsertErr:    item.ErrStaleItem,
			wantUpserted: []item.Item{{ID: "sku-1", Name: "Mug", PriceCents: 4990, UpdatedAt: updatedAt}},
		},
		{
			name:         "repository_error_is_returned",
			message:      valid,
			upsertErr:    errDatabase,
			wantErr:      errDatabase,
			wantUpserted: []item.Item{{ID: "sku-1", Name: "Mug", PriceCents: 4990, UpdatedAt: updatedAt}},
		},
		{
			name:    "invalid_message_never_reaches_repository",
			message: item.SyncMessage{Name: "Mug", UpdatedAt: updatedAt},
			wantErr: item.ErrInvalidItem,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository := &fakeRepository{upsertErr: tt.upsertErr}
			service := item.NewService(repository, slog.New(slog.NewTextHandler(io.Discard, nil)))

			err := service.Sync(t.Context(), tt.message)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Sync() error = %v, want %v", err, tt.wantErr)
			}

			if diff := cmp.Diff(tt.wantUpserted, repository.upserted); diff != "" {
				t.Errorf("Sync() upserted mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
