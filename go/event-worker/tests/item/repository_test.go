package item_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/vinnedev/boilerplates/go/event-worker/services/item"
	"github.com/vinnedev/boilerplates/go/event-worker/tests/testdatabase"
)

func TestPostgresRepository(t *testing.T) {
	repository := item.NewPostgresRepository(testdatabase.Start(t))
	ctx := t.Context()

	original := item.Item{ID: "sku-1", Name: "Mug", PriceCents: 4990, UpdatedAt: updatedAt}
	newer := item.Item{ID: "sku-1", Name: "Large mug", PriceCents: 5990, UpdatedAt: updatedAt.Add(time.Minute)}
	older := item.Item{ID: "sku-1", Name: "Old mug", PriceCents: 990, UpdatedAt: updatedAt.Add(-time.Minute)}

	if _, err := repository.FindByID(ctx, "sku-1"); !errors.Is(err, item.ErrItemNotFound) {
		t.Fatalf("FindByID() before insert error = %v, want %v", err, item.ErrItemNotFound)
	}

	steps := []struct {
		name       string
		value      item.Item
		wantErr    error
		wantStored item.Item
	}{
		{name: "insert", value: original, wantStored: original},
		{name: "same_version_is_stale", value: original, wantErr: item.ErrStaleItem, wantStored: original},
		{name: "newer_update_applied", value: newer, wantStored: newer},
		{name: "older_update_rejected", value: older, wantErr: item.ErrStaleItem, wantStored: newer},
	}

	for _, step := range steps {
		if err := repository.Upsert(ctx, step.value); !errors.Is(err, step.wantErr) {
			t.Fatalf("%s: Upsert() error = %v, want %v", step.name, err, step.wantErr)
		}

		got, err := repository.FindByID(ctx, "sku-1")
		if err != nil {
			t.Fatalf("%s: FindByID() error = %v, want nil", step.name, err)
		}

		if diff := cmp.Diff(step.wantStored, got); diff != "" {
			t.Errorf("%s: stored item mismatch (-want +got):\n%s", step.name, diff)
		}
	}
}
