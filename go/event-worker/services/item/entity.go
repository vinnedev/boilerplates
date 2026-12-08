package item

import "time"

type Item struct {
	ID         string
	Name       string
	PriceCents int64
	UpdatedAt  time.Time
}
