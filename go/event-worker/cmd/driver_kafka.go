package main

import (
	"context"
	"log/slog"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker/kafka"
)

func newKafkaSubscriber(_ context.Context, logger *slog.Logger) (subscriber, error) {
	cfg, err := kafka.DefaultConfig()
	if err != nil {
		return nil, err
	}

	return kafka.NewSubscriber(cfg, logger)
}
