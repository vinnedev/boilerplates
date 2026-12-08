package main

import (
	"context"
	"log/slog"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker/amqp"
)

func newAMQPSubscriber(_ context.Context, logger *slog.Logger) (subscriber, error) {
	cfg, err := amqp.DefaultConfig()
	if err != nil {
		return nil, err
	}

	return amqp.NewSubscriber(cfg, logger)
}
