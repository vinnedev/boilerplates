package amqp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	amqp091 "github.com/rabbitmq/amqp091-go"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
)

var (
	ErrStreamClosed = errors.New("amqp delivery stream closed")
	ErrConnecting   = errors.New("amqp connection attempt in progress")
)

type Subscriber struct {
	config  Config
	logger  *slog.Logger
	mu      sync.Mutex
	current *session
}

func NewSubscriber(cfg Config, logger *slog.Logger) (*Subscriber, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return &Subscriber{config: cfg, logger: logger}, nil
}

func (s *Subscriber) Subscribe(ctx context.Context, deliveries chan<- broker.Delivery) error {
	for {
		err := s.consume(ctx, deliveries)
		if ctx.Err() != nil {
			return nil
		}

		s.logger.Warn("amqp subscription interrupted",
			slog.String("queue", s.config.Queue),
			slog.String("error", err.Error()),
			slog.String("reconnect_in", s.config.ReconnectDelay.String()),
		)

		select {
		case <-ctx.Done():
			return nil
		case <-time.After(s.config.ReconnectDelay):
		}
	}
}

func (s *Subscriber) Ping(ctx context.Context) error {
	if !s.mu.TryLock() {
		return ErrConnecting
	}

	defer s.mu.Unlock()

	_, err := s.ensure(ctx)

	return err
}

func (s *Subscriber) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.current == nil {
		return nil
	}

	err := s.current.close()
	s.current = nil

	return err
}

func (s *Subscriber) consume(ctx context.Context, deliveries chan<- broker.Delivery) error {
	current, err := s.session(ctx)
	if err != nil {
		return err
	}

	if err = current.consume.Qos(s.config.Prefetch, 0, false); err != nil {
		s.discard(current)

		return fmt.Errorf("set prefetch: %w", err)
	}

	stream, err := current.consume.Consume(s.config.Queue, s.config.ConsumerTag, false, false, false, false, nil)
	if err != nil {
		s.discard(current)

		return fmt.Errorf("consume %q: %w", s.config.Queue, err)
	}

	s.logger.Info("amqp subscription started", slog.String("queue", s.config.Queue))

	for {
		select {
		case <-ctx.Done():
			return s.cancel(current, stream)
		case raw, ok := <-stream:
			if !ok {
				s.discard(current)

				return ErrStreamClosed
			}

			select {
			case deliveries <- newDelivery(current, s.config, raw):
			case <-ctx.Done():
				_ = raw.Nack(false, true)

				return s.cancel(current, stream)
			}
		}
	}
}

func (s *Subscriber) cancel(current *session, stream <-chan amqp091.Delivery) error {
	err := current.consume.Cancel(s.config.ConsumerTag, false)

	for raw := range stream {
		_ = raw.Nack(false, true)
	}

	if err != nil && !errors.Is(err, amqp091.ErrClosed) {
		return fmt.Errorf("cancel consumer: %w", err)
	}

	return nil
}

func (s *Subscriber) session(ctx context.Context) (*session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.ensure(ctx)
}

func (s *Subscriber) ensure(ctx context.Context) (*session, error) {
	if s.current != nil && !s.current.closed() {
		return s.current, nil
	}

	current, err := dial(ctx, s.config)
	if err != nil {
		return nil, err
	}

	s.current = current

	return current, nil
}

func (s *Subscriber) discard(failed *session) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.current != failed {
		return
	}

	_ = failed.close()
	s.current = nil
}
