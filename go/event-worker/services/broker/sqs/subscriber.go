package sqs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awssqs "github.com/aws/aws-sdk-go-v2/service/sqs"
	sqstypes "github.com/aws/aws-sdk-go-v2/service/sqs/types"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
)

var ErrClosed = errors.New("sqs subscriber closed")

const (
	receiveGrace         = 10 * time.Second
	allMessageAttributes = "All"
	releaseOnCancel      = "cancelled"
	releaseOnHoldLimit   = "hold_limit"
)

var receiveSystemAttributes = []sqstypes.MessageSystemAttributeName{
	sqstypes.MessageSystemAttributeNameApproximateReceiveCount,
	sqstypes.MessageSystemAttributeNameSentTimestamp,
	sqstypes.MessageSystemAttributeNameMessageGroupId,
}

type Subscriber struct {
	config     Config
	logger     *slog.Logger
	connection *connection
	closed     atomic.Bool
}

func NewSubscriber(ctx context.Context, cfg Config, logger *slog.Logger) (*Subscriber, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	current, err := connect(ctx, cfg)
	if err != nil {
		return nil, err
	}

	return &Subscriber{config: cfg, logger: logger, connection: current}, nil
}

func (s *Subscriber) Subscribe(ctx context.Context, deliveries chan<- broker.Delivery) error {
	if s.closed.Load() {
		return ErrClosed
	}

	s.logger.Info("sqs subscription started", slog.String("queue", s.config.QueueURL))

	for {
		if s.closed.Load() {
			return ErrClosed
		}

		err := s.poll(ctx, deliveries)
		if ctx.Err() != nil {
			return nil
		}

		if err == nil {
			continue
		}

		s.logger.Warn("sqs receive failed",
			slog.String("queue", s.config.QueueURL),
			slog.String("error", err.Error()),
			slog.String("retry_in", s.config.ReceiveErrorDelay.String()),
		)

		if !s.pause(ctx) {
			return nil
		}
	}
}

func (s *Subscriber) Ping(ctx context.Context) error {
	return s.connection.ping(ctx, s.config.QueueURL, s.config.DeadLetterQueueURL)
}

func (s *Subscriber) Close() error {
	s.closed.Store(true)

	return nil
}

func (s *Subscriber) poll(ctx context.Context, deliveries chan<- broker.Delivery) error {
	receivedAt := time.Now()

	receiveCtx, cancel := context.WithTimeout(ctx, s.config.WaitTime+receiveGrace)
	defer cancel()

	output, err := s.connection.client.ReceiveMessage(receiveCtx, &awssqs.ReceiveMessageInput{
		QueueUrl:                    aws.String(s.config.QueueURL),
		MaxNumberOfMessages:         batchSize(s.config.MaxMessages),
		WaitTimeSeconds:             seconds(s.config.WaitTime),
		VisibilityTimeout:           seconds(s.config.VisibilityTimeout),
		MessageSystemAttributeNames: receiveSystemAttributes,
		MessageAttributeNames:       []string{allMessageAttributes},
	})
	if err != nil {
		return fmt.Errorf("receive from %q: %w", s.config.QueueURL, err)
	}

	s.handOff(ctx, deliveries, output.Messages, receivedAt)

	return nil
}

func (s *Subscriber) handOff(ctx context.Context, deliveries chan<- broker.Delivery, messages []sqstypes.Message, receivedAt time.Time) {
	if len(messages) == 0 {
		return
	}

	holdExpired := time.NewTimer(time.Until(receivedAt.Add(s.config.holdLimit())))
	defer holdExpired.Stop()

	for index, raw := range messages {
		select {
		case deliveries <- newDelivery(s.connection, s.config, raw, receivedAt):
		case <-ctx.Done():
			s.release(ctx, messages[index:], releaseOnCancel)

			return
		case <-holdExpired.C:
			s.release(ctx, messages[index:], releaseOnHoldLimit)

			return
		}
	}
}

func (s *Subscriber) release(ctx context.Context, messages []sqstypes.Message, cause string) {
	releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), releaseTimeout)
	defer cancel()

	entries := make([]sqstypes.ChangeMessageVisibilityBatchRequestEntry, 0, len(messages))

	for index, raw := range messages {
		entries = append(entries, sqstypes.ChangeMessageVisibilityBatchRequestEntry{
			Id:                aws.String(strconv.Itoa(index)),
			ReceiptHandle:     raw.ReceiptHandle,
			VisibilityTimeout: 0,
		})
	}

	output, err := s.connection.client.ChangeMessageVisibilityBatch(releaseCtx, &awssqs.ChangeMessageVisibilityBatchInput{
		QueueUrl: aws.String(s.config.QueueURL),
		Entries:  entries,
	})
	if err != nil {
		s.logger.Warn("sqs release failed",
			slog.String("queue", s.config.QueueURL),
			slog.String("cause", cause),
			slog.Int("messages", len(messages)),
			slog.String("error", err.Error()),
		)

		return
	}

	if len(output.Failed) > 0 {
		s.logger.Warn("sqs release partially failed",
			slog.String("queue", s.config.QueueURL),
			slog.String("cause", cause),
			slog.Int("messages", len(messages)),
			slog.Int("failed", len(output.Failed)),
		)

		return
	}

	s.logger.Info("sqs messages released",
		slog.String("queue", s.config.QueueURL),
		slog.String("cause", cause),
		slog.Int("messages", len(messages)),
	)
}

func (s *Subscriber) pause(ctx context.Context) bool {
	timer := time.NewTimer(s.config.ReceiveErrorDelay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
