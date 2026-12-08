package amqp

import (
	"context"
	"sync"
	"time"

	amqp091 "github.com/rabbitmq/amqp091-go"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
)

type Publisher struct {
	config  Config
	mu      sync.Mutex
	current *session
}

func NewPublisher(cfg Config) (*Publisher, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return &Publisher{config: cfg}, nil
}

func (p *Publisher) Publish(ctx context.Context, message broker.Message) error {
	current, err := p.session(ctx)
	if err != nil {
		return err
	}

	exchange, key := p.route(message.Key)

	if err := current.publishConfirmed(ctx, exchange, key, toPublishing(message)); err != nil {
		if current.closed() {
			p.reset(current)
		}

		return err
	}

	return nil
}

func (p *Publisher) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.current == nil {
		return nil
	}

	err := p.current.close()
	p.current = nil

	return err
}

func (p *Publisher) session(ctx context.Context) (*session, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.current != nil && !p.current.closed() {
		return p.current, nil
	}

	current, err := dial(ctx, p.config)
	if err != nil {
		return nil, err
	}

	p.current = current

	return current, nil
}

func (p *Publisher) reset(failed *session) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.current != failed {
		return
	}

	_ = failed.close()
	p.current = nil
}

func (p *Publisher) route(key string) (string, string) {
	if p.config.Exchange == "" {
		return "", p.config.Queue
	}

	if key != "" {
		return p.config.Exchange, key
	}

	return p.config.Exchange, p.config.bindingKey()
}

func toPublishing(message broker.Message) amqp091.Publishing {
	headers := amqp091.Table{}

	for key, value := range message.Headers {
		if _, routing := routingHeaders[key]; routing {
			continue
		}

		headers[key] = value
	}

	timestamp := message.Timestamp
	if timestamp.IsZero() {
		timestamp = time.Now().UTC()
	}

	return amqp091.Publishing{
		Headers:      headers,
		ContentType:  "application/json",
		DeliveryMode: amqp091.Persistent,
		MessageId:    message.ID,
		Timestamp:    timestamp,
		Body:         message.Body,
	}
}
