package broker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"
)

const maxReasonLength = 512

const (
	outcomeAcked        = "acked"
	outcomeRetried      = "retried"
	outcomeDeadLettered = "dead_lettered"
)

type Worker struct {
	subscriber  Subscriber
	handler     Handler
	config      WorkerConfig
	classifiers []Classifier
	logger      *slog.Logger
}

func NewWorker(
	subscriber Subscriber,
	handler Handler,
	cfg WorkerConfig,
	logger *slog.Logger,
	classifiers ...Classifier,
) (*Worker, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	if subscriber == nil || handler == nil || logger == nil {
		return nil, fmt.Errorf("%w: subscriber, handler and logger are required", ErrInvalidConfig)
	}

	return &Worker{
		subscriber:  subscriber,
		handler:     handler,
		config:      cfg,
		classifiers: classifiers,
		logger:      logger,
	}, nil
}

func (w *Worker) Run(ctx context.Context) error {
	deliveries := make(chan Delivery)
	group, groupCtx := errgroup.WithContext(ctx)
	settleCtx := context.WithoutCancel(ctx)

	group.Go(func() error {
		defer close(deliveries)

		if err := w.subscriber.Subscribe(groupCtx, deliveries); err != nil {
			return fmt.Errorf("subscribe: %w", err)
		}

		return nil
	})

	for range w.config.Concurrency {
		group.Go(func() error {
			for delivery := range deliveries {
				w.process(settleCtx, delivery)
			}

			return nil
		})
	}

	return group.Wait()
}

func (w *Worker) process(ctx context.Context, delivery Delivery) {
	message := delivery.Message()
	started := time.Now()

	err := w.handle(ctx, message)
	outcome, settleErr := w.settle(ctx, delivery, message, err)

	attributes := []any{
		slog.String("message_id", message.ID),
		slog.Int("attempt", message.Attempt),
		slog.String("outcome", outcome),
		slog.Int64("duration_ms", time.Since(started).Milliseconds()),
	}

	if err != nil {
		attributes = append(attributes, slog.String("error", reason(err.Error())))
	}

	if settleErr != nil {
		w.logger.Error("message settlement failed", append(attributes, slog.String("settle_error", reason(settleErr.Error())))...)

		return
	}

	if outcome == outcomeDeadLettered {
		w.logger.Error("message dead-lettered", attributes...)

		return
	}

	w.logger.Info("message processed", attributes...)
}

func (w *Worker) handle(ctx context.Context, message Message) (err error) {
	handlerCtx, cancel := context.WithTimeout(ctx, w.config.HandlerTimeout)
	defer cancel()

	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("%w: %v", ErrHandlerPanic, recovered)
		}
	}()

	return w.handler(handlerCtx, message)
}

func (w *Worker) settle(ctx context.Context, delivery Delivery, message Message, cause error) (string, error) {
	settleCtx, cancel := context.WithTimeout(ctx, w.config.SettleTimeout)
	defer cancel()

	if cause == nil {
		return outcomeAcked, delivery.Ack(settleCtx)
	}

	if w.permanent(cause) {
		return outcomeDeadLettered, delivery.DeadLetter(settleCtx, reason(cause.Error()))
	}

	if w.config.Retry.Exhausted(message.Attempt) {
		return outcomeDeadLettered, delivery.DeadLetter(settleCtx, reason("retries exhausted: "+cause.Error()))
	}

	return outcomeRetried, delivery.Retry(settleCtx, w.config.Retry.Delay(message.Attempt))
}

func (w *Worker) permanent(err error) bool {
	if errors.Is(err, ErrPermanent) {
		return true
	}

	for _, classify := range w.classifiers {
		if classify(err) {
			return true
		}
	}

	return false
}

func reason(text string) string {
	if len(text) <= maxReasonLength {
		return text
	}

	return strings.ToValidUTF8(text[:maxReasonLength], "")
}
