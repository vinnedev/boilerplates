package main

import (
	"context"
	"log/slog"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker/pubsub"
)

func newPubSubSubscriber(ctx context.Context, logger *slog.Logger) (subscriber, error) {
	cfg, err := pubsub.DefaultConfig()
	if err != nil {
		return nil, err
	}

	return pubsub.NewSubscriber(ctx, cfg, logger)
}
