package pubsub

import (
	"context"
	"fmt"

	pubsubv2 "cloud.google.com/go/pubsub/v2"
)

func connect(ctx context.Context, projectID string) (*pubsubv2.Client, error) {
	client, err := pubsubv2.NewClient(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("create pubsub client: %w", err)
	}

	return client, nil
}

func newReceiver(client *pubsubv2.Client, cfg Config) *pubsubv2.Subscriber {
	receiver := client.Subscriber(cfg.Subscription)

	receiver.ReceiveSettings.MaxOutstandingMessages = cfg.MaxOutstandingMessages
	receiver.ReceiveSettings.MaxExtension = cfg.MaxExtension
	receiver.ReceiveSettings.NumGoroutines = 1
	receiver.ReceiveSettings.ShutdownOptions = &pubsubv2.ShutdownOptions{
		Behavior: pubsubv2.ShutdownBehaviorWaitForProcessing,
		Timeout:  -1,
	}

	return receiver
}

func closeClient(client *pubsubv2.Client) error {
	if err := client.Close(); err != nil {
		return fmt.Errorf("close pubsub client: %w", err)
	}

	return nil
}
