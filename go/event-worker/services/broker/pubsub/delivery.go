package pubsub

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"sync"
	"time"

	pubsubv2 "cloud.google.com/go/pubsub/v2"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
)

const maxAttributeValueBytes = 1024

const (
	attributeDeadLetterReason     = "dead_letter_reason"
	attributeOriginalSubscription = "original_subscription"
	attributeOriginalMessageID    = "original_message_id"
	attributeFailedAt             = "failed_at"
)

var (
	ErrAlreadySettled  = errors.New("pubsub delivery already settled")
	ErrNotAcknowledged = errors.New("pubsub acknowledgement rejected")
)

type delivery struct {
	raw          *pubsubv2.Message
	message      broker.Message
	deadLetters  *pubsubv2.Publisher
	subscription string
	settleOnce   sync.Once
	settled      chan struct{}
}

func newDelivery(raw *pubsubv2.Message, deadLetters *pubsubv2.Publisher, subscription string) *delivery {
	return &delivery{
		raw:          raw,
		message:      toMessage(raw),
		deadLetters:  deadLetters,
		subscription: subscription,
		settled:      make(chan struct{}),
	}
}

func (d *delivery) Message() broker.Message {
	return d.message
}

func (d *delivery) Ack(ctx context.Context) error {
	return d.settle(ctx, "ack", d.raw.AckWithResult)
}

func (d *delivery) Retry(ctx context.Context, _ time.Duration) error {
	return d.settle(ctx, "nack", d.raw.NackWithResult)
}

func (d *delivery) DeadLetter(ctx context.Context, reason string) error {
	result := d.deadLetters.Publish(ctx, &pubsubv2.Message{
		Data:       d.raw.Data,
		Attributes: d.deadLetterAttributes(reason),
	})

	if _, err := result.Get(ctx); err != nil {
		return errors.Join(
			fmt.Errorf("publish dead letter to %s: %w", d.deadLetters, err),
			d.settle(ctx, "nack", d.raw.NackWithResult),
		)
	}

	return d.settle(ctx, "ack", d.raw.AckWithResult)
}

func (d *delivery) settle(ctx context.Context, operation string, acknowledge func() *pubsubv2.AckResult) error {
	var result *pubsubv2.AckResult

	d.settleOnce.Do(func() {
		result = acknowledge()

		close(d.settled)
	})

	if result == nil {
		return fmt.Errorf("%s message %s: %w", operation, d.message.ID, ErrAlreadySettled)
	}

	status, err := result.Get(ctx)
	if err != nil {
		return fmt.Errorf("%s message %s: %w", operation, d.message.ID, err)
	}

	if status != pubsubv2.AcknowledgeStatusSuccess {
		return fmt.Errorf("%s message %s: %w: status %d", operation, d.message.ID, ErrNotAcknowledged, status)
	}

	return nil
}

func (d *delivery) release() {
	d.settleOnce.Do(func() {
		d.raw.Nack()
		close(d.settled)
	})
}

func (d *delivery) deadLetterAttributes(reason string) map[string]string {
	attributes := maps.Clone(d.raw.Attributes)
	if attributes == nil {
		attributes = make(map[string]string, 4)
	}

	attributes[attributeDeadLetterReason] = truncate(reason, maxAttributeValueBytes)
	attributes[attributeOriginalSubscription] = d.subscription
	attributes[attributeOriginalMessageID] = d.raw.ID
	attributes[attributeFailedAt] = time.Now().UTC().Format(time.RFC3339Nano)

	return attributes
}

func toMessage(raw *pubsubv2.Message) broker.Message {
	headers := maps.Clone(raw.Attributes)
	if headers == nil {
		headers = map[string]string{}
	}

	return broker.Message{
		ID:        raw.ID,
		Key:       raw.OrderingKey,
		Body:      raw.Data,
		Headers:   headers,
		Attempt:   attempt(raw.DeliveryAttempt),
		Timestamp: raw.PublishTime,
	}
}

func attempt(deliveryAttempt *int) int {
	if deliveryAttempt == nil {
		return 1
	}

	return max(*deliveryAttempt, 1)
}

func truncate(text string, limit int) string {
	if len(text) <= limit {
		return text
	}

	return strings.ToValidUTF8(text[:limit], "")
}
