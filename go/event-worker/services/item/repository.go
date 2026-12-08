package item

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository interface {
	Upsert(ctx context.Context, value Item) error
	FindByID(ctx context.Context, id string) (Item, error)
}

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

const upsertItem = `
	INSERT INTO items (id, name, price_cents, updated_at)
	VALUES ($1, $2, $3, $4)
	ON CONFLICT (id) DO UPDATE
	SET name = EXCLUDED.name,
		price_cents = EXCLUDED.price_cents,
		updated_at = EXCLUDED.updated_at
	WHERE items.updated_at < EXCLUDED.updated_at
`

const selectItemByID = `
	SELECT id, name, price_cents, updated_at
	FROM items
	WHERE id = $1
`

func (r *PostgresRepository) Upsert(ctx context.Context, value Item) error {
	tag, err := r.pool.Exec(ctx, upsertItem, value.ID, value.Name, value.PriceCents, value.UpdatedAt)
	if err != nil {
		return fmt.Errorf("upsert item %s: %w", value.ID, err)
	}

	if tag.RowsAffected() == 0 {
		return ErrStaleItem
	}

	return nil
}

func (r *PostgresRepository) FindByID(ctx context.Context, id string) (Item, error) {
	var value Item

	err := r.pool.QueryRow(ctx, selectItemByID, id).Scan(
		&value.ID,
		&value.Name,
		&value.PriceCents,
		&value.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Item{}, ErrItemNotFound
	}

	if err != nil {
		return Item{}, fmt.Errorf("find item %s: %w", id, err)
	}

	return value, nil
}
