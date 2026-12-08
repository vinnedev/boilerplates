package item

import (
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const MessageTypeSynced = "item.synced"

const (
	maxIDLength   = 128
	maxNameLength = 200
	maxClockSkew  = 5 * time.Minute
)

type SyncMessage struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	PriceCents int64     `json:"price_cents"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func (m SyncMessage) ToItem() (Item, error) {
	id := strings.TrimSpace(m.ID)
	name := strings.TrimSpace(m.Name)

	if id == "" || len(id) > maxIDLength {
		return Item{}, fmt.Errorf("%w: id must have 1 to %d bytes", ErrInvalidItem, maxIDLength)
	}

	if strings.ContainsFunc(id, unicode.IsControl) || strings.ContainsFunc(name, unicode.IsControl) {
		return Item{}, fmt.Errorf("%w: id and name must not contain control characters", ErrInvalidItem)
	}

	if name == "" || utf8.RuneCountInString(name) > maxNameLength {
		return Item{}, fmt.Errorf("%w: name must have 1 to %d characters", ErrInvalidItem, maxNameLength)
	}

	if m.PriceCents < 0 {
		return Item{}, fmt.Errorf("%w: price_cents must not be negative", ErrInvalidItem)
	}

	if m.UpdatedAt.IsZero() {
		return Item{}, fmt.Errorf("%w: updated_at is required", ErrInvalidItem)
	}

	if time.Until(m.UpdatedAt) > maxClockSkew {
		return Item{}, fmt.Errorf("%w: updated_at is more than %s in the future", ErrInvalidItem, maxClockSkew)
	}

	return Item{
		ID:         id,
		Name:       name,
		PriceCents: m.PriceCents,
		UpdatedAt:  m.UpdatedAt.UTC(),
	}, nil
}
