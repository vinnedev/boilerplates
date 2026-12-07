package ping_rep

import (
	"context"
	"fmt"

	"github.com/jmoiron/sqlx"
)

type repoSqlx struct {
	writer *sqlx.DB
	reader *sqlx.DB
}

func NewSqlxRepository(writer, reader *sqlx.DB) PingRepository {
	return &repoSqlx{writer: writer, reader: reader}
}

func (repository *repoSqlx) Check(ctx context.Context) error {
	if err := repository.writer.PingContext(ctx); err != nil {
		return fmt.Errorf("ping writer database: %w", err)
	}

	if err := repository.reader.PingContext(ctx); err != nil {
		return fmt.Errorf("ping reader database: %w", err)
	}

	return nil
}
