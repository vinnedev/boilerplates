package items_rep

import (
	"context"
	"errors"

	"github.com/vinnedev/boilerplates/go/http/domain/entities"
)

var (
	ErrNotFound  = errors.New("item not found")
	ErrNameTaken = errors.New("item name is already taken")
)

type ItemRepository interface {
	Create(ctx context.Context, name string) (*entities.Item, error)
	GetByID(ctx context.Context, id int64) (*entities.Item, error)
	ListAfter(ctx context.Context, after int64, limit int) ([]entities.Item, error)
}
