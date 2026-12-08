package item

import (
	"context"
	"errors"
	"log/slog"
)

type Service struct {
	repository Repository
	logger     *slog.Logger
}

func NewService(repository Repository, logger *slog.Logger) *Service {
	return &Service{repository: repository, logger: logger}
}

func (s *Service) Sync(ctx context.Context, message SyncMessage) error {
	value, err := message.ToItem()
	if err != nil {
		return err
	}

	err = s.repository.Upsert(ctx, value)
	if errors.Is(err, ErrStaleItem) {
		s.logger.InfoContext(ctx, "stale item ignored", slog.String("item_id", value.ID))

		return nil
	}

	return err
}
