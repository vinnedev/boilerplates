package pubsub

import (
	"context"
	"fmt"
	"maps"

	pubsubv2 "cloud.google.com/go/pubsub/v2"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
)

type Publisher struct {
	client *pubsubv2.Client
	topic  *pubsubv2.Publisher
}

func NewPublisher(ctx context.Context, cfg Config) (*Publisher, error) {
	if err := cfg.validatePublisher(); err != nil {
		return nil, err
	}

	client, err := connect(ctx, cfg.ProjectID)
	if err != nil {
		return nil, err
	}

	topic := client.Publisher(cfg.Topic)
	topic.EnableMessageOrdering = true

	return &Publisher{client: client, topic: topic}, nil
}

func (p *Publisher) Publish(ctx context.Context, message broker.Message) error {
	result := p.topic.Publish(ctx, &pubsubv2.Message{
		Data:        message.Body,
		Attributes:  maps.Clone(message.Headers),
		OrderingKey: message.Key,
	})

	if _, err := result.Get(ctx); err != nil {
		p.resume(message.Key)

		return fmt.Errorf("publish to %s: %w", p.topic, err)
	}

	return nil
}

func (p *Publisher) Close() error {
	p.topic.Stop()

	return closeClient(p.client)
}

func (p *Publisher) resume(orderingKey string) {
	if orderingKey == "" {
		return
	}

	p.topic.ResumePublish(orderingKey)
}
