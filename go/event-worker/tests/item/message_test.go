package item_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/vinnedev/boilerplates/go/event-worker/services/item"
)

var updatedAt = time.Date(2026, 12, 7, 18, 0, 0, 0, time.UTC)

func TestSyncMessageToItem(t *testing.T) {
	saoPaulo := time.FixedZone("-03", -3*60*60)

	tests := []struct {
		name    string
		message item.SyncMessage
		want    item.Item
		wantErr error
	}{
		{
			name:    "valid",
			message: item.SyncMessage{ID: "sku-1", Name: "Mug", PriceCents: 4990, UpdatedAt: updatedAt},
			want:    item.Item{ID: "sku-1", Name: "Mug", PriceCents: 4990, UpdatedAt: updatedAt},
		},
		{
			name:    "trims_text_and_normalizes_time",
			message: item.SyncMessage{ID: " sku-1 ", Name: " Mug ", UpdatedAt: updatedAt.In(saoPaulo)},
			want:    item.Item{ID: "sku-1", Name: "Mug", UpdatedAt: updatedAt},
		},
		{
			name:    "missing_id",
			message: item.SyncMessage{Name: "Mug", UpdatedAt: updatedAt},
			wantErr: item.ErrInvalidItem,
		},
		{
			name:    "blank_name",
			message: item.SyncMessage{ID: "sku-1", Name: "  ", UpdatedAt: updatedAt},
			wantErr: item.ErrInvalidItem,
		},
		{
			name:    "name_too_long",
			message: item.SyncMessage{ID: "sku-1", Name: strings.Repeat("a", 201), UpdatedAt: updatedAt},
			wantErr: item.ErrInvalidItem,
		},
		{
			name:    "negative_price",
			message: item.SyncMessage{ID: "sku-1", Name: "Mug", PriceCents: -1, UpdatedAt: updatedAt},
			wantErr: item.ErrInvalidItem,
		},
		{
			name:    "missing_updated_at",
			message: item.SyncMessage{ID: "sku-1", Name: "Mug"},
			wantErr: item.ErrInvalidItem,
		},
		{
			name:    "name_with_multibyte_characters_within_limit",
			message: item.SyncMessage{ID: "sku-1", Name: strings.Repeat("ç", 200), UpdatedAt: updatedAt},
			want:    item.Item{ID: "sku-1", Name: strings.Repeat("ç", 200), UpdatedAt: updatedAt},
		},
		{
			name:    "id_too_long",
			message: item.SyncMessage{ID: strings.Repeat("a", 129), Name: "Mug", UpdatedAt: updatedAt},
			wantErr: item.ErrInvalidItem,
		},
		{
			name:    "id_with_control_character",
			message: item.SyncMessage{ID: "sku\x00-1", Name: "Mug", UpdatedAt: updatedAt},
			wantErr: item.ErrInvalidItem,
		},
		{
			name:    "name_with_control_character",
			message: item.SyncMessage{ID: "sku-1", Name: "Mu\x00g", UpdatedAt: updatedAt},
			wantErr: item.ErrInvalidItem,
		},
		{
			name:    "updated_at_far_in_the_future",
			message: item.SyncMessage{ID: "sku-1", Name: "Mug", UpdatedAt: time.Now().Add(time.Hour)},
			wantErr: item.ErrInvalidItem,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.message.ToItem()
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("ToItem() error = %v, want %v", err, tt.wantErr)
			}

			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("ToItem() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestIsPermanent(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "invalid_item", err: item.ErrInvalidItem, want: true},
		{name: "wrapped_invalid_item", err: errors.Join(errors.New("context"), item.ErrInvalidItem), want: true},
		{name: "stale_item", err: item.ErrStaleItem, want: false},
		{name: "unrelated", err: errors.New("connection refused"), want: false},
		{name: "nil", err: nil, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := item.IsPermanent(tt.err); got != tt.want {
				t.Errorf("IsPermanent(%v) = %t, want %t", tt.err, got, tt.want)
			}
		})
	}
}
