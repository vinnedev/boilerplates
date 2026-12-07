package items_rep

import (
	"context"
	"fmt"

	"example.com/microservice/domain/entities"

	"github.com/jmoiron/sqlx"
)

type repoSqlx struct {
	writer *sqlx.DB
	reader *sqlx.DB
}

func NewSqlxRepository(writer, reader *sqlx.DB) ItemRepository {
	return &repoSqlx{writer: writer, reader: reader}
}

func (repository *repoSqlx) GetByID(ctx context.Context, id int64) (*entities.Item, error) {
	item := new(entities.Item)

	if err := repository.reader.GetContext(ctx, item, "SELECT id, name FROM items WHERE id = ?", id); err != nil {
		return nil, fmt.Errorf("get item by ID: %w", err)
	}

	return item, nil
}
