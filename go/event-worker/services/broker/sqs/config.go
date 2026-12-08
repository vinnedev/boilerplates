package sqs

import (
	"cmp"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/vinnedev/boilerplates/go/event-worker/config"
)

var ErrInvalidConfig = errors.New("invalid sqs config")

const (
	maxBatchSize      = 10
	maxWaitTime       = 20 * time.Second
	maxVisibility     = 12 * time.Hour
	fifoQueueSuffix   = ".fifo"
	defaultVisibility = 2 * time.Minute
)

var endpointSchemes = map[string]struct{}{
	"http":  {},
	"https": {},
}

type Config struct {
	QueueURL           string
	DeadLetterQueueURL string
	Region             string
	Endpoint           string
	WaitTime           time.Duration
	VisibilityTimeout  time.Duration
	MaxMessages        int
	ProcessingTimeout  time.Duration
	ReceiveErrorDelay  time.Duration
	DeadLetterBackoff  time.Duration
}

func DefaultConfig() (Config, error) {
	waitTime, err := config.Duration("SQS_WAIT_TIME", maxWaitTime)
	if err != nil {
		return Config{}, err
	}

	visibility, err := config.Duration("SQS_VISIBILITY_TIMEOUT", defaultVisibility)
	if err != nil {
		return Config{}, err
	}

	maxMessages, err := config.Int("SQS_MAX_MESSAGES", 0)
	if err != nil {
		return Config{}, err
	}

	if maxMessages < 0 || maxMessages > maxBatchSize {
		return Config{}, fmt.Errorf("%w: SQS_MAX_MESSAGES must be between 1 and %d, or empty", ErrInvalidConfig, maxBatchSize)
	}

	receiveErrorDelay, err := config.Duration("SQS_RECEIVE_ERROR_DELAY", 5*time.Second)
	if err != nil {
		return Config{}, err
	}

	deadLetterBackoff, err := config.Duration("SQS_DEAD_LETTER_BACKOFF", 30*time.Second)
	if err != nil {
		return Config{}, err
	}

	return Config{
		QueueURL:           config.String("SQS_QUEUE_URL", ""),
		DeadLetterQueueURL: config.String("SQS_DLQ_URL", ""),
		Region:             config.String("SQS_REGION", ""),
		Endpoint:           config.String("SQS_ENDPOINT", ""),
		WaitTime:           waitTime,
		VisibilityTimeout:  visibility,
		MaxMessages:        maxMessages,
		ReceiveErrorDelay:  receiveErrorDelay,
		DeadLetterBackoff:  deadLetterBackoff,
	}, nil
}

func (c Config) ForWorker(concurrency int, processing time.Duration) Config {
	c.MaxMessages = min(cmp.Or(c.MaxMessages, maxBatchSize), max(concurrency, 1))
	c.ProcessingTimeout = processing

	if isFIFO(c.QueueURL) {
		c.MaxMessages = 1
	}

	return c
}

func (c Config) Validate() error {
	if err := validateURL("queue url", c.QueueURL); err != nil {
		return err
	}

	if err := validateURL("dead-letter queue url", c.DeadLetterQueueURL); err != nil {
		return err
	}

	if c.Endpoint != "" {
		if err := validateURL("endpoint", c.Endpoint); err != nil {
			return err
		}
	}

	if isFIFO(c.QueueURL) != isFIFO(c.DeadLetterQueueURL) {
		return fmt.Errorf("%w: queue and dead-letter queue must both be fifo or both standard", ErrInvalidConfig)
	}

	if c.MaxMessages < 1 || c.MaxMessages > maxBatchSize {
		return fmt.Errorf("%w: max messages must be between 1 and %d", ErrInvalidConfig, maxBatchSize)
	}

	if isFIFO(c.QueueURL) && c.MaxMessages != 1 {
		return fmt.Errorf("%w: fifo queues receive one message at a time to keep group order", ErrInvalidConfig)
	}

	if c.WaitTime < time.Second || c.WaitTime > maxWaitTime || c.WaitTime%time.Second != 0 {
		return fmt.Errorf("%w: wait time must be whole seconds between 1s and %v", ErrInvalidConfig, maxWaitTime)
	}

	if c.VisibilityTimeout < time.Second || c.VisibilityTimeout > maxVisibility || c.VisibilityTimeout%time.Second != 0 {
		return fmt.Errorf("%w: visibility timeout must be whole seconds between 1s and %v", ErrInvalidConfig, maxVisibility)
	}

	if c.ProcessingTimeout <= 0 || c.VisibilityTimeout <= c.ProcessingTimeout+c.WaitTime {
		return fmt.Errorf("%w: visibility timeout %v must exceed the processing timeout %v plus the wait time %v", ErrInvalidConfig, c.VisibilityTimeout, c.ProcessingTimeout, c.WaitTime)
	}

	if c.ReceiveErrorDelay <= 0 || c.DeadLetterBackoff <= 0 {
		return fmt.Errorf("%w: receive error delay and dead-letter backoff must be positive", ErrInvalidConfig)
	}

	return nil
}

func (c Config) holdLimit() time.Duration {
	return c.VisibilityTimeout - c.ProcessingTimeout
}

func validateURL(name, raw string) error {
	if raw == "" {
		return fmt.Errorf("%w: %s is required", ErrInvalidConfig, name)
	}

	parsed, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("%w: %s is not a valid url", ErrInvalidConfig, name)
	}

	if _, ok := endpointSchemes[parsed.Scheme]; !ok || parsed.Host == "" {
		return fmt.Errorf("%w: %s must be an absolute http or https url", ErrInvalidConfig, name)
	}

	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return fmt.Errorf("%w: %s must not carry user info, query or fragment", ErrInvalidConfig, name)
	}

	return nil
}

func isFIFO(queueURL string) bool {
	return strings.HasSuffix(queueURL, fifoQueueSuffix)
}
