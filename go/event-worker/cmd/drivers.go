package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
)

type subscriber interface {
	broker.Subscriber
	io.Closer
	Ping(ctx context.Context) error
}

type driverFactory func(ctx context.Context, logger *slog.Logger) (subscriber, error)

var drivers = map[string]driverFactory{
	"amqp":   newAMQPSubscriber,
	"kafka":  newKafkaSubscriber,
	"pubsub": newPubSubSubscriber,
	"push":   newPushSubscriber,
	"sqs":    newSQSSubscriber,
}

func newSubscriber(ctx context.Context, name string, logger *slog.Logger) (subscriber, error) {
	factory, ok := drivers[name]
	if !ok {
		return nil, fmt.Errorf("unknown broker driver %q", name)
	}

	return factory(ctx, logger)
}

func closeWithLog(resource io.Closer, name string, logger *slog.Logger) {
	if err := resource.Close(); err != nil {
		logger.Warn("close failed", slog.String("resource", name), slog.String("error", err.Error()))
	}
}
