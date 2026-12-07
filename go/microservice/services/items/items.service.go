package items

import (
	"context"
	"errors"
	"fmt"
	"time"

	"example.com/microservice/contracts"
	"example.com/microservice/lib"
)

const requestTimeout = 10 * time.Second

var errInvalidItemID = errors.New("invalid item ID")

func GetByID(ctx context.Context, id int64) (*contracts.ItemResponse, error) {
	if id < 1 {
		return nil, errInvalidItemID
	}

	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	repositories, err := lib.UseSqlx()
	if err != nil {
		return nil, fmt.Errorf("initialize repositories: %w", err)
	}

	item, err := repositories.Items.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get item: %w", err)
	}

	return &contracts.ItemResponse{
		ID:   item.ID,
		Name: item.Name,
	}, nil
}
