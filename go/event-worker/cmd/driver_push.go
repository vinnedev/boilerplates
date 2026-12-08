package main

import (
	"context"
	"log/slog"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker/push"
)

func newPushSubscriber(_ context.Context, logger *slog.Logger) (subscriber, error) {
	cfg, err := push.DefaultConfig()
	if err != nil {
		return nil, err
	}

	return push.NewSubscriber(cfg, logger)
}
