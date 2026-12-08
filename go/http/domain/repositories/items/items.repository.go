package items_rep

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/vinnedev/boilerplates/go/http/domain/entities"
)

const uniqueViolation = "23505"

const insertItem = `
	INSERT INTO items (name)
	VALUES ($1)
	RETURNING id, name, created_at
`

const selectItemByID = `
	SELECT id, name, created_at
	FROM items
	WHERE id = $1
`

const selectItemsAfter = `
	SELECT id, name, created_at
	FROM items
	WHERE id > $1
	ORDER BY id
	LIMIT $2
`

type repository struct {
	writer *pgxpool.Pool
	reader *pgxpool.Pool
}

func NewRepository(writer, reader *pgxpool.Pool) ItemRepository {
	return &repository{writer: writer, reader: reader}
}

func (repository *repository) Create(ctx context.Context, name string) (*entities.Item, error) {
	item, err := queryItem(ctx, repository.writer, insertItem, name)
	if isUniqueViolation(err) {
		return nil, fmt.Errorf("insert item: %w: %w", ErrNameTaken, err)
	}

	if err != nil {
		return nil, fmt.Errorf("insert item: %w", err)
	}

	return item, nil
}

func (repository *repository) GetByID(ctx context.Context, id int64) (*entities.Item, error) {
	item, err := queryItem(ctx, repository.writer, selectItemByID, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("select item %d: %w: %w", id, ErrNotFound, err)
	}

	if err != nil {
		return nil, fmt.Errorf("select item %d: %w", id, err)
	}

	return item, nil
}

func (repository *repository) ListAfter(ctx context.Context, after int64, limit int) ([]entities.Item, error) {
	rows, err := repository.reader.Query(ctx, selectItemsAfter, after, limit)
	if err != nil {
		return nil, fmt.Errorf("select items after %d: %w", after, err)
	}

	items, err := pgx.CollectRows(rows, pgx.RowToStructByName[entities.Item])
	if err != nil {
		return nil, fmt.Errorf("collect items after %d: %w", after, err)
	}

	return items, nil
}

func queryItem(ctx context.Context, pool *pgxpool.Pool, statement string, arguments ...any) (*entities.Item, error) {
	rows, err := pool.Query(ctx, statement, arguments...)
	if err != nil {
		return nil, err
	}

	return pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByName[entities.Item])
}

func isUniqueViolation(err error) bool {
	var databaseError *pgconn.PgError

	return errors.As(err, &databaseError) && databaseError.Code == uniqueViolation
}
