package pubsub

import (
	"errors"
	"fmt"
	"time"

	"github.com/vinnedev/boilerplates/go/event-worker/config"
	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
)

var ErrInvalidConfig = errors.New("invalid pubsub config")

type Config struct {
	ProjectID              string
	Subscription           string
	Topic                  string
	DeadLetterTopic        string
	MaxOutstandingMessages int
	MaxExtension           time.Duration
	ReceiveRetryDelay      time.Duration
}

func DefaultConfig() (Config, error) {
	worker, err := broker.DefaultWorkerConfig()
	if err != nil {
		return Config{}, err
	}

	maxOutstanding, err := config.Int("PUBSUB_MAX_OUTSTANDING_MESSAGES", worker.Concurrency)
	if err != nil {
		return Config{}, err
	}

	maxExtension, err := config.Duration("PUBSUB_MAX_EXTENSION", 10*time.Minute)
	if err != nil {
		return Config{}, err
	}

	receiveRetryDelay, err := config.Duration("PUBSUB_RECEIVE_RETRY_DELAY", 5*time.Second)
	if err != nil {
		return Config{}, err
	}

	return Config{
		ProjectID:              config.String("PUBSUB_PROJECT_ID", ""),
		Subscription:           config.String("PUBSUB_SUBSCRIPTION", ""),
		Topic:                  config.String("PUBSUB_TOPIC", ""),
		DeadLetterTopic:        config.String("PUBSUB_DLQ_TOPIC", ""),
		MaxOutstandingMessages: maxOutstanding,
		MaxExtension:           maxExtension,
		ReceiveRetryDelay:      receiveRetryDelay,
	}, nil
}

func (c Config) Validate() error {
	if c.ProjectID == "" || c.Subscription == "" || c.DeadLetterTopic == "" {
		return fmt.Errorf("%w: project id, subscription and dead-letter topic are required", ErrInvalidConfig)
	}

	if c.MaxOutstandingMessages < 1 || c.MaxExtension <= 0 || c.ReceiveRetryDelay <= 0 {
		return fmt.Errorf("%w: max outstanding messages, max extension and receive retry delay must be positive", ErrInvalidConfig)
	}

	return nil
}

func (c Config) validatePublisher() error {
	if c.ProjectID == "" || c.Topic == "" {
		return fmt.Errorf("%w: project id and topic are required to publish", ErrInvalidConfig)
	}

	return nil
}
