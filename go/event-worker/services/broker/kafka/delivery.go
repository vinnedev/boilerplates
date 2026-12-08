package kafka

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
)

const (
	headerAttempt           = "x-attempt"
	headerNotBefore         = "x-not-before"
	headerDeadLetterReason  = "x-dead-letter-reason"
	headerOriginalTopic     = "x-original-topic"
	headerOriginalPartition = "x-original-partition"
	headerOriginalOffset    = "x-original-offset"
	maxReasonBytes          = 1024
)

var (
	ErrRevoked = errors.New("kafka partition no longer assigned to this subscriber")
	ErrSettled = errors.New("kafka delivery already settled")
)

type delivery struct {
	subscriber *Subscriber
	record     *kgo.Record
	ticket     Ticket
	message    broker.Message
	settled    atomic.Bool
}

func newDelivery(subscriber *Subscriber, record *kgo.Record, ticket Ticket) *delivery {
	return &delivery{
		subscriber: subscriber,
		record:     record,
		ticket:     ticket,
		message:    toMessage(record, record.Topic == subscriber.config.RetryTopic),
	}
}

func (d *delivery) Message() broker.Message {
	return d.message
}

func (d *delivery) Ack(context.Context) error {
	if !d.settled.CompareAndSwap(false, true) {
		return fmt.Errorf("ack %s: %w", d.message.ID, ErrSettled)
	}

	defer d.subscriber.release(d.message.Key)

	if !d.subscriber.tracker.Complete(d.ticket) {
		return fmt.Errorf("ack %s: %w", d.message.ID, ErrRevoked)
	}

	return nil
}

func (d *delivery) Retry(ctx context.Context, delay time.Duration) error {
	releaseAt := time.Now().Add(max(delay, 0)).UTC()

	return d.forward(ctx, d.subscriber.config.RetryTopic,
		kgo.RecordHeader{Key: headerAttempt, Value: []byte(strconv.Itoa(d.message.Attempt + 1))},
		kgo.RecordHeader{Key: headerNotBefore, Value: []byte(releaseAt.Format(time.RFC3339Nano))},
	)
}

func (d *delivery) DeadLetter(ctx context.Context, reason string) error {
	return d.forward(ctx, d.subscriber.config.DeadLetterTopic,
		kgo.RecordHeader{Key: headerDeadLetterReason, Value: []byte(sanitizeReason(reason))},
	)
}

func (d *delivery) forward(ctx context.Context, topic string, headers ...kgo.RecordHeader) error {
	if !d.settled.CompareAndSwap(false, true) {
		return fmt.Errorf("forward %s to %q: %w", d.message.ID, topic, ErrSettled)
	}

	if !d.subscriber.tracker.Owns(d.ticket) {
		d.subscriber.release(d.message.Key)

		return fmt.Errorf("forward %s to %q: %w", d.message.ID, topic, ErrRevoked)
	}

	forwarded := &kgo.Record{
		Topic:   topic,
		Key:     d.record.Key,
		Value:   d.record.Value,
		Headers: mergeHeaders(d.record.Headers, append(d.origin(), headers...)),
	}

	return produce(ctx, d.subscriber.producer, forwarded, func(err error) error {
		return d.resolve(topic, err)
	})
}

func (d *delivery) resolve(topic string, err error) error {
	if err != nil {
		d.subscriber.requeue(d.record, d.ticket)

		return fmt.Errorf("produce %s to %q: %w", d.message.ID, topic, err)
	}

	defer d.subscriber.release(d.message.Key)

	if !d.subscriber.tracker.Complete(d.ticket) {
		return fmt.Errorf("mark %s after produce to %q: %w", d.message.ID, topic, ErrRevoked)
	}

	return nil
}

func (d *delivery) origin() []kgo.RecordHeader {
	if _, forwarded := d.message.Headers[headerOriginalTopic]; forwarded && d.record.Topic == d.subscriber.config.RetryTopic {
		return nil
	}

	return []kgo.RecordHeader{
		{Key: headerOriginalTopic, Value: []byte(d.record.Topic)},
		{Key: headerOriginalPartition, Value: []byte(strconv.FormatInt(int64(d.record.Partition), 10))},
		{Key: headerOriginalOffset, Value: []byte(strconv.FormatInt(d.record.Offset, 10))},
	}
}

func mergeHeaders(current, replacements []kgo.RecordHeader) []kgo.RecordHeader {
	replaced := make(map[string]struct{}, len(replacements))

	for _, header := range replacements {
		replaced[header.Key] = struct{}{}
	}

	merged := make([]kgo.RecordHeader, 0, len(current)+len(replacements))

	for _, header := range current {
		if _, ok := replaced[header.Key]; !ok {
			merged = append(merged, header)
		}
	}

	return append(merged, replacements...)
}

func toMessage(record *kgo.Record, retried bool) broker.Message {
	headers := make(map[string]string, len(record.Headers))

	for _, header := range record.Headers {
		headers[header.Key] = string(header.Value)
	}

	return broker.Message{
		ID:        fmt.Sprintf("%s/%d/%d", record.Topic, record.Partition, record.Offset),
		Key:       string(record.Key),
		Body:      record.Value,
		Headers:   headers,
		Attempt:   attempt(headers[headerAttempt], retried),
		Timestamp: record.Timestamp,
	}
}

func attempt(value string, retried bool) int {
	number, err := strconv.Atoi(value)
	if err != nil || !retried {
		return 1
	}

	return max(number, 1)
}

func notBefore(record *kgo.Record) time.Time {
	for _, header := range record.Headers {
		if header.Key != headerNotBefore {
			continue
		}

		releaseAt, err := time.Parse(time.RFC3339Nano, string(header.Value))
		if err != nil {
			return time.Time{}
		}

		return releaseAt
	}

	return time.Time{}
}

func sanitizeReason(reason string) string {
	clean := strings.Map(printable, strings.ToValidUTF8(reason, string(unicode.ReplacementChar)))
	if len(clean) <= maxReasonBytes {
		return clean
	}

	return strings.ToValidUTF8(clean[:maxReasonBytes], "")
}

func printable(char rune) rune {
	if !unicode.IsPrint(char) {
		return ' '
	}

	return char
}
