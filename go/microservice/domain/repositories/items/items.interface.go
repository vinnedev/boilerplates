package items_rep

import (
	"context"

	"example.com/microservice/domain/entities"
)

type ItemRepository interface {
	GetByID(ctx context.Context, id int64) (*entities.Item, error)
}
