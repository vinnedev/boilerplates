package ping_rep

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	freshness   = time.Second
	pingTimeout = 2 * time.Second
)

type repository struct {
	writer *pgxpool.Pool
	reader *pgxpool.Pool

	mutex     sync.Mutex
	checkedAt time.Time
	failure   error
}

func NewRepository(writer, reader *pgxpool.Pool) PingRepository {
	return &repository{writer: writer, reader: reader}
}

func (repository *repository) Check(ctx context.Context) error {
	repository.mutex.Lock()
	defer repository.mutex.Unlock()

	if !repository.checkedAt.IsZero() && time.Since(repository.checkedAt) < freshness {
		return repository.failure
	}

	pingCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), pingTimeout)
	defer cancel()

	repository.failure = repository.ping(pingCtx)
	repository.checkedAt = time.Now()

	return repository.failure
}

func (repository *repository) ping(ctx context.Context) error {
	if err := repository.writer.Ping(ctx); err != nil {
		return fmt.Errorf("ping writer database: %w", err)
	}

	if repository.reader == repository.writer {
		return nil
	}

	if err := repository.reader.Ping(ctx); err != nil {
		return fmt.Errorf("ping reader database: %w", err)
	}

	return nil
}
