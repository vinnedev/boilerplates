package sqs

import (
	"context"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/aws/aws-sdk-go-v2/aws"
	awssqs "github.com/aws/aws-sdk-go-v2/service/sqs"
	sqstypes "github.com/aws/aws-sdk-go-v2/service/sqs/types"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
)

var (
	ErrInvalidBody         = errors.New("sqs message body must be valid UTF-8")
	ErrMissingMessageGroup = errors.New("fifo queue requires a message key")
)

type Publisher struct {
	config     Config
	connection *connection
}

func NewPublisher(ctx context.Context, cfg Config) (*Publisher, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	current, err := connect(ctx, cfg)
	if err != nil {
		return nil, err
	}

	return &Publisher{config: cfg, connection: current}, nil
}

func (p *Publisher) Publish(ctx context.Context, message broker.Message) error {
	input, err := p.sendInput(message)
	if err != nil {
		return err
	}

	if _, err := p.connection.client.SendMessage(ctx, input); err != nil {
		return fmt.Errorf("send message to %q: %w", p.config.QueueURL, err)
	}

	return nil
}

func (p *Publisher) Close() error {
	return nil
}

func (p *Publisher) sendInput(message broker.Message) (*awssqs.SendMessageInput, error) {
	if !utf8.Valid(message.Body) {
		return nil, ErrInvalidBody
	}

	input := &awssqs.SendMessageInput{
		QueueUrl:          aws.String(p.config.QueueURL),
		MessageBody:       aws.String(string(message.Body)),
		MessageAttributes: toAttributes(message.Headers),
	}

	if message.Key != "" {
		input.MessageGroupId = aws.String(message.Key)
	}

	if !isFIFO(p.config.QueueURL) {
		return input, nil
	}

	if message.Key == "" {
		return nil, ErrMissingMessageGroup
	}

	if message.ID != "" {
		input.MessageDeduplicationId = aws.String(message.ID)
	}

	return input, nil
}

func toAttributes(headers map[string]string) map[string]sqstypes.MessageAttributeValue {
	attributes := make(map[string]sqstypes.MessageAttributeValue, len(headers))

	for name, value := range headers {
		if value == "" {
			continue
		}

		attributes[name] = stringAttribute(value)
	}

	return attributes
}
