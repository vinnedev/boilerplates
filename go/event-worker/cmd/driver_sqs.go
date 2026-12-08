package main

import (
	"context"
	"log/slog"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
	"github.com/vinnedev/boilerplates/go/event-worker/services/broker/sqs"
)

func newSQSSubscriber(ctx context.Context, logger *slog.Logger) (subscriber, error) {
	cfg, err := sqs.DefaultConfig()
	if err != nil {
		return nil, err
	}

	workerConfig, err := broker.DefaultWorkerConfig()
	if err != nil {
		return nil, err
	}

	cfg = cfg.ForWorker(workerConfig.Concurrency, workerConfig.HandlerTimeout+workerConfig.SettleTimeout)

	return sqs.NewSubscriber(ctx, cfg, logger)
}
