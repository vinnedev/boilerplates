package broker

import (
	"context"
	"time"
)

type Message struct {
	ID        string
	Key       string
	Body      []byte
	Headers   map[string]string
	Attempt   int
	Timestamp time.Time
}

type Handler func(ctx context.Context, message Message) error

type Delivery interface {
	Message() Message
	Ack(ctx context.Context) error
	Retry(ctx context.Context, delay time.Duration) error
	DeadLetter(ctx context.Context, reason string) error
}

type Subscriber interface {
	Subscribe(ctx context.Context, deliveries chan<- Delivery) error
}

type Publisher interface {
	Publish(ctx context.Context, message Message) error
}
