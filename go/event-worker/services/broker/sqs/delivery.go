package sqs

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awssqs "github.com/aws/aws-sdk-go-v2/service/sqs"
	sqstypes "github.com/aws/aws-sdk-go-v2/service/sqs/types"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
)

const (
	AttributeDeadLetterReason  = "dead_letter_reason"
	AttributeOriginalQueue     = "original_queue"
	AttributeOriginalMessageID = "original_message_id"

	maxMessageAttributes = 10
	releaseTimeout       = 5 * time.Second
	unknownValue         = "unknown"
	defaultDeadLetterKey = "dead-letter"
	stringDataType       = "String"
)

type delivery struct {
	connection *connection
	config     Config
	raw        sqstypes.Message
	message    broker.Message
	receivedAt time.Time
}

func newDelivery(current *connection, cfg Config, raw sqstypes.Message, receivedAt time.Time) *delivery {
	return &delivery{
		connection: current,
		config:     cfg,
		raw:        raw,
		message:    toMessage(raw),
		receivedAt: receivedAt,
	}
}

func (d *delivery) Message() broker.Message {
	return d.message
}

func (d *delivery) Ack(ctx context.Context) error {
	_, err := d.connection.client.DeleteMessage(ctx, &awssqs.DeleteMessageInput{
		QueueUrl:      aws.String(d.config.QueueURL),
		ReceiptHandle: d.raw.ReceiptHandle,
	})
	if err != nil {
		return fmt.Errorf("delete message %q: %w", d.message.ID, err)
	}

	return nil
}

func (d *delivery) Retry(ctx context.Context, delay time.Duration) error {
	visibility := RetryVisibility(delay, time.Since(d.receivedAt))

	if err := d.changeVisibility(ctx, visibility); err != nil {
		return fmt.Errorf("retry message %q: %w", d.message.ID, err)
	}

	return nil
}

func (d *delivery) DeadLetter(ctx context.Context, reason string) error {
	input := &awssqs.SendMessageInput{
		QueueUrl:          aws.String(d.config.DeadLetterQueueURL),
		MessageBody:       d.raw.Body,
		MessageAttributes: d.deadLetterAttributes(reason),
	}

	if isFIFO(d.config.DeadLetterQueueURL) {
		input.MessageGroupId = aws.String(cmp.Or(d.message.Key, defaultDeadLetterKey))
		input.MessageDeduplicationId = d.raw.MessageId
	}

	if _, err := d.connection.client.SendMessage(ctx, input); err != nil {
		sendErr := fmt.Errorf("send message %q to dead-letter queue: %w", d.message.ID, err)

		return errors.Join(sendErr, d.backOff(ctx))
	}

	return d.Ack(ctx)
}

func (d *delivery) backOff(ctx context.Context) error {
	backOffCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), releaseTimeout)
	defer cancel()

	visibility := RetryVisibility(d.config.DeadLetterBackoff, time.Since(d.receivedAt))

	if err := d.changeVisibility(backOffCtx, visibility); err != nil {
		return fmt.Errorf("back off message %q: %w", d.message.ID, err)
	}

	return nil
}

func (d *delivery) changeVisibility(ctx context.Context, seconds int32) error {
	_, err := d.connection.client.ChangeMessageVisibility(ctx, &awssqs.ChangeMessageVisibilityInput{
		QueueUrl:          aws.String(d.config.QueueURL),
		ReceiptHandle:     d.raw.ReceiptHandle,
		VisibilityTimeout: seconds,
	})
	if err != nil {
		return fmt.Errorf("change visibility to %ds: %w", seconds, err)
	}

	return nil
}

func (d *delivery) deadLetterAttributes(reason string) map[string]sqstypes.MessageAttributeValue {
	attributes := map[string]sqstypes.MessageAttributeValue{
		AttributeDeadLetterReason:  stringAttribute(cmp.Or(attributeText(reason), unknownValue)),
		AttributeOriginalQueue:     stringAttribute(d.config.QueueURL),
		AttributeOriginalMessageID: stringAttribute(cmp.Or(d.message.ID, unknownValue)),
	}

	for _, name := range slices.Sorted(maps.Keys(d.raw.MessageAttributes)) {
		if len(attributes) >= maxMessageAttributes {
			break
		}

		if _, reserved := attributes[name]; reserved {
			continue
		}

		attributes[name] = d.raw.MessageAttributes[name]
	}

	return attributes
}

func RetryVisibility(delay, held time.Duration) int32 {
	remaining := (maxVisibility - held).Truncate(time.Second)
	requested := max(delay, 0) + time.Second - 1

	return seconds(min(requested, remaining))
}

func attributeText(value string) string {
	return strings.Map(func(char rune) rune {
		if validAttributeRune(char) {
			return char
		}

		return -1
	}, value)
}

func validAttributeRune(char rune) bool {
	if char == '\t' || char == '\n' || char == '\r' {
		return true
	}

	if char < 0x20 || (char >= 0xD800 && char <= 0xDFFF) {
		return false
	}

	return char != 0xFFFE && char != 0xFFFF
}

func toMessage(raw sqstypes.Message) broker.Message {
	headers := make(map[string]string, len(raw.MessageAttributes))

	for name, value := range raw.MessageAttributes {
		if value.StringValue != nil {
			headers[name] = *value.StringValue
		}
	}

	return broker.Message{
		ID:        aws.ToString(raw.MessageId),
		Key:       raw.Attributes[string(sqstypes.MessageSystemAttributeNameMessageGroupId)],
		Body:      []byte(aws.ToString(raw.Body)),
		Headers:   headers,
		Attempt:   attempt(raw.Attributes[string(sqstypes.MessageSystemAttributeNameApproximateReceiveCount)]),
		Timestamp: sentAt(raw.Attributes[string(sqstypes.MessageSystemAttributeNameSentTimestamp)]),
	}
}

func attempt(value string) int {
	count, err := strconv.Atoi(value)
	if err != nil {
		return 1
	}

	return max(count, 1)
}

func sentAt(value string) time.Time {
	milliseconds, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return time.Time{}
	}

	return time.UnixMilli(milliseconds).UTC()
}

func stringAttribute(value string) sqstypes.MessageAttributeValue {
	return sqstypes.MessageAttributeValue{
		DataType:    aws.String(stringDataType),
		StringValue: aws.String(value),
	}
}

func seconds(duration time.Duration) int32 {
	whole := int64(duration / time.Second)

	if whole <= 0 {
		return 0
	}

	if whole > math.MaxInt32 {
		return math.MaxInt32
	}

	return int32(whole)
}

func batchSize(messages int) int32 {
	return int32(min(max(messages, 1), maxBatchSize))
}
