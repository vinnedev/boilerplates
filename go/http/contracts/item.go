package contracts

import "time"

type CreateItemRequest struct {
	Name string `json:"name"`
}

type ItemResponse struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

type ItemListResponse struct {
	Items     []ItemResponse `json:"items"`
	NextAfter *int64         `json:"next_after,omitempty"`
}
