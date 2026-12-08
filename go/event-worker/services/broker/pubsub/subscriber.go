package pubsub

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	pubsubv2 "cloud.google.com/go/pubsub/v2"
	"cloud.google.com/go/pubsub/v2/apiv1/pubsubpb"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
)

var (
	ErrClosed         = errors.New("pubsub subscriber closed")
	ErrReceiveStopped = errors.New("pubsub receive stopped without cancellation")
)

const inspectTimeout = 10 * time.Second

type Subscriber struct {
	config      Config
	logger      *slog.Logger
	client      *pubsubv2.Client
	receiver    *pubsubv2.Subscriber
	deadLetters *pubsubv2.Publisher
	closing     chan struct{}
	receives    sync.WaitGroup
	mu          sync.Mutex
	closed      bool
}

func NewSubscriber(ctx context.Context, cfg Config, logger *slog.Logger) (*Subscriber, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	client, err := connect(ctx, cfg.ProjectID)
	if err != nil {
		return nil, err
	}

	return &Subscriber{
		config:      cfg,
		logger:      logger,
		client:      client,
		receiver:    newReceiver(client, cfg),
		deadLetters: client.Publisher(cfg.DeadLetterTopic),
		closing:     make(chan struct{}),
	}, nil
}

func (s *Subscriber) Subscribe(ctx context.Context, deliveries chan<- broker.Delivery) error {
	s.inspect(ctx)

	for {
		err := s.receive(ctx, deliveries)
		if ctx.Err() != nil {
			return nil
		}

		if errors.Is(err, ErrClosed) {
			return err
		}

		s.logger.Warn("pubsub subscription interrupted",
			slog.String("subscription", s.receiver.String()),
			slog.String("error", err.Error()),
			slog.String("retry_in", s.config.ReceiveRetryDelay.String()),
		)

		if err := s.pause(ctx); err != nil {
			return err
		}
	}
}

func (s *Subscriber) Ping(ctx context.Context) error {
	if _, err := s.subscription(ctx); err != nil {
		return err
	}

	return nil
}

func (s *Subscriber) Close() error {
	s.mu.Lock()

	if s.closed {
		s.mu.Unlock()

		return nil
	}

	s.closed = true
	close(s.closing)
	s.mu.Unlock()

	s.receives.Wait()
	s.deadLetters.Stop()

	return closeClient(s.client)
}

func (s *Subscriber) receive(ctx context.Context, deliveries chan<- broker.Delivery) error {
	gate := newHandoff(deliveries)
	defer gate.stop()

	receiveCtx, cancelReceive := context.WithCancel(context.WithoutCancel(ctx))
	defer cancelReceive()

	finished := make(chan error, 1)

	err := s.start(func() {
		finished <- s.receiver.Receive(receiveCtx, func(_ context.Context, raw *pubsubv2.Message) {
			s.dispatch(gate, raw)
		})
	})
	if err != nil {
		return err
	}

	s.logger.Info("pubsub subscription started", slog.String("subscription", s.receiver.String()))

	select {
	case err := <-finished:
		return receiveError(err)
	case <-ctx.Done():
		return nil
	case <-s.closing:
		return ErrClosed
	}
}

func (s *Subscriber) start(run func()) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return ErrClosed
	}

	s.receives.Go(run)

	return nil
}

func (s *Subscriber) dispatch(gate *handoff, raw *pubsubv2.Message) {
	current := newDelivery(raw, s.deadLetters, s.receiver.String())

	if !gate.offer(current) {
		current.release()

		return
	}

	select {
	case <-current.settled:
	case <-s.closing:
		current.release()
	}
}

func (s *Subscriber) pause(ctx context.Context) error {
	timer := time.NewTimer(s.config.ReceiveRetryDelay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return nil
	case <-s.closing:
		return ErrClosed
	case <-timer.C:
		return nil
	}
}

func (s *Subscriber) subscription(ctx context.Context) (*pubsubpb.Subscription, error) {
	subscription, err := s.client.SubscriptionAdminClient.GetSubscription(ctx, &pubsubpb.GetSubscriptionRequest{
		Subscription: s.receiver.String(),
	})
	if err != nil {
		return nil, fmt.Errorf("get subscription %s: %w", s.receiver.String(), err)
	}

	return subscription, nil
}

func (s *Subscriber) inspect(ctx context.Context) {
	inspectCtx, cancel := context.WithTimeout(ctx, inspectTimeout)
	defer cancel()

	subscription, err := s.subscription(inspectCtx)
	if err != nil {
		s.logger.Warn("pubsub subscription inspection failed", slog.String("error", err.Error()))

		return
	}

	attributes := []any{
		slog.String("subscription", subscription.GetName()),
		slog.Int("max_outstanding_messages", s.config.MaxOutstandingMessages),
		slog.Int("max_delivery_attempts", int(subscription.GetDeadLetterPolicy().GetMaxDeliveryAttempts())),
		slog.String("minimum_backoff", subscription.GetRetryPolicy().GetMinimumBackoff().AsDuration().String()),
		slog.String("maximum_backoff", subscription.GetRetryPolicy().GetMaximumBackoff().AsDuration().String()),
	}

	if subscription.GetDeadLetterPolicy() == nil {
		s.logger.Warn("pubsub subscription has no dead letter policy, attempts stay at 1 and retries never exhaust", attributes...)

		return
	}

	s.logger.Info("pubsub subscription inspected", attributes...)
}

func receiveError(err error) error {
	if err == nil {
		return ErrReceiveStopped
	}

	return fmt.Errorf("receive: %w", err)
}
