package items

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/vinnedev/boilerplates/go/http/contracts"
	"github.com/vinnedev/boilerplates/go/http/domain/entities"
	items_rep "github.com/vinnedev/boilerplates/go/http/domain/repositories/items"
	"github.com/vinnedev/boilerplates/go/http/lib"
)

const operationTimeout = 5 * time.Second

var (
	ErrNotFound  = items_rep.ErrNotFound
	ErrNameTaken = items_rep.ErrNameTaken
)

func Create(ctx context.Context, input contracts.CreateItemRequest) (*contracts.ItemResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()

	repositories, err := lib.Repositories()
	if err != nil {
		return nil, fmt.Errorf("create item: %w", err)
	}

	item, err := repositories.Items.Create(ctx, input.Name)
	if err != nil {
		return nil, fmt.Errorf("create item: %w", err)
	}

	slog.InfoContext(ctx, "item created", slog.Int64("item_id", item.ID))

	return toResponse(*item), nil
}

func GetByID(ctx context.Context, id int64) (*contracts.ItemResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()

	repositories, err := lib.Repositories()
	if err != nil {
		return nil, fmt.Errorf("get item: %w", err)
	}

	item, err := repositories.Items.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get item: %w", err)
	}

	return toResponse(*item), nil
}

func List(ctx context.Context, after int64, limit int) (*contracts.ItemListResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()

	repositories, err := lib.Repositories()
	if err != nil {
		return nil, fmt.Errorf("list items: %w", err)
	}

	items, err := repositories.Items.ListAfter(ctx, after, limit+1)
	if err != nil {
		return nil, fmt.Errorf("list items: %w", err)
	}

	visible := items[:min(len(items), limit)]
	page := &contracts.ItemListResponse{Items: make([]contracts.ItemResponse, 0, len(visible))}

	for _, item := range visible {
		page.Items = append(page.Items, *toResponse(item))
	}

	if len(items) > limit {
		page.NextAfter = &visible[len(visible)-1].ID
	}

	return page, nil
}

func toResponse(item entities.Item) *contracts.ItemResponse {
	return &contracts.ItemResponse{
		ID:        item.ID,
		Name:      item.Name,
		CreatedAt: item.CreatedAt.UTC(),
	}
}
