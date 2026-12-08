package kafka

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
)

type Publisher struct {
	config Config
	client *kgo.Client
}

func NewPublisher(cfg Config) (*Publisher, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	client, err := newProducer(cfg, nil)
	if err != nil {
		return nil, err
	}

	return &Publisher{config: cfg, client: client}, nil
}

func (p *Publisher) Publish(ctx context.Context, message broker.Message) error {
	return produce(ctx, p.client, p.record(message), func(err error) error {
		if err != nil {
			return fmt.Errorf("produce to %q: %w", p.config.Topic, err)
		}

		return nil
	})
}

func (p *Publisher) Close() error {
	p.client.Close()

	return nil
}

func (p *Publisher) record(message broker.Message) *kgo.Record {
	record := &kgo.Record{
		Topic:     p.config.Topic,
		Value:     message.Body,
		Timestamp: message.Timestamp,
		Headers:   make([]kgo.RecordHeader, 0, len(message.Headers)),
	}

	if message.Key != "" {
		record.Key = []byte(message.Key)
	}

	for _, key := range slices.Sorted(maps.Keys(message.Headers)) {
		record.Headers = append(record.Headers, kgo.RecordHeader{Key: key, Value: []byte(message.Headers[key])})
	}

	return record
}
