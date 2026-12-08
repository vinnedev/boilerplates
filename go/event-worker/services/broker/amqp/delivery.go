package amqp

import (
	"context"
	"fmt"
	"strconv"
	"time"

	amqp091 "github.com/rabbitmq/amqp091-go"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
)

const (
	headerAttempt          = "x-attempt"
	headerDeadLetterReason = "x-dead-letter-reason"
	headerOriginalQueue    = "x-original-queue"
	headerFailedAt         = "x-failed-at"
)

var routingHeaders = map[string]struct{}{
	"CC":  {},
	"BCC": {},
}

type delivery struct {
	session *session
	config  Config
	raw     amqp091.Delivery
	message broker.Message
}

func newDelivery(current *session, cfg Config, raw amqp091.Delivery) *delivery {
	return &delivery{
		session: current,
		config:  cfg,
		raw:     raw,
		message: toMessage(raw),
	}
}

func (d *delivery) Message() broker.Message {
	return d.message
}

func (d *delivery) Ack(context.Context) error {
	if err := d.raw.Ack(false); err != nil {
		return fmt.Errorf("ack: %w", err)
	}

	return nil
}

func (d *delivery) Retry(ctx context.Context, delay time.Duration) error {
	headers := d.headers()
	headers[headerAttempt] = int64(d.message.Attempt + 1)

	publishing := d.republish(headers)
	publishing.Expiration = strconv.FormatInt(max(delay.Milliseconds(), 1), 10)

	return d.forward(ctx, d.config.RetryQueue(), publishing)
}

func (d *delivery) DeadLetter(ctx context.Context, reason string) error {
	headers := d.headers()
	headers[headerDeadLetterReason] = reason
	headers[headerOriginalQueue] = d.config.Queue
	headers[headerFailedAt] = time.Now().UTC().Format(time.RFC3339Nano)

	return d.forward(ctx, d.config.DeadLetterQueue(), d.republish(headers))
}

func (d *delivery) forward(ctx context.Context, queue string, publishing amqp091.Publishing) error {
	if err := d.session.publishConfirmed(ctx, "", queue, publishing); err != nil {
		d.pause(ctx)

		_ = d.raw.Nack(false, true)

		if d.session.publish.IsClosed() {
			_ = d.session.close()
		}

		return err
	}

	return d.Ack(ctx)
}

func (d *delivery) pause(ctx context.Context) {
	timer := time.NewTimer(d.config.ReconnectDelay)
	defer timer.Stop()

	select {
	case <-timer.C:
	case <-ctx.Done():
	}
}

func (d *delivery) headers() amqp091.Table {
	headers := amqp091.Table{}

	for key, value := range d.raw.Headers {
		if _, routing := routingHeaders[key]; routing {
			continue
		}

		headers[key] = value
	}

	return headers
}

func (d *delivery) republish(headers amqp091.Table) amqp091.Publishing {
	return amqp091.Publishing{
		Headers:       headers,
		ContentType:   d.raw.ContentType,
		DeliveryMode:  amqp091.Persistent,
		CorrelationId: d.raw.CorrelationId,
		MessageId:     d.raw.MessageId,
		Timestamp:     d.raw.Timestamp,
		Type:          d.raw.Type,
		Body:          d.raw.Body,
	}
}

func toMessage(raw amqp091.Delivery) broker.Message {
	headers := make(map[string]string, len(raw.Headers))

	for key, value := range raw.Headers {
		if text, ok := value.(string); ok {
			headers[key] = text
		}
	}

	return broker.Message{
		ID:        raw.MessageId,
		Key:       raw.RoutingKey,
		Body:      raw.Body,
		Headers:   headers,
		Attempt:   attempt(raw.Headers[headerAttempt]),
		Timestamp: raw.Timestamp,
	}
}

func attempt(value any) int {
	switch number := value.(type) {
	case int64:
		return max(int(number), 1)
	case int32:
		return max(int(number), 1)
	case int:
		return max(number, 1)
	default:
		return 1
	}
}
