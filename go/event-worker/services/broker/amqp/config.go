package amqp

import (
	"errors"
	"fmt"
	"time"

	amqp091 "github.com/rabbitmq/amqp091-go"

	"github.com/vinnedev/boilerplates/go/event-worker/config"
)

var ErrInvalidConfig = errors.New("invalid amqp config")

var exchangeTypes = map[string]struct{}{
	"direct":  {},
	"fanout":  {},
	"topic":   {},
	"headers": {},
}

type Config struct {
	URL             string
	Queue           string
	Exchange        string
	ExchangeType    string
	RoutingKey      string
	ConsumerTag     string
	Prefetch        int
	Heartbeat       time.Duration
	ReconnectDelay  time.Duration
	ConnectTimeout  time.Duration
	DeclareTopology bool
}

func DefaultConfig() (Config, error) {
	prefetch, err := config.Int("AMQP_PREFETCH", 4)
	if err != nil {
		return Config{}, err
	}

	heartbeat, err := config.Duration("AMQP_HEARTBEAT", 10*time.Second)
	if err != nil {
		return Config{}, err
	}

	reconnectDelay, err := config.Duration("AMQP_RECONNECT_DELAY", 5*time.Second)
	if err != nil {
		return Config{}, err
	}

	connectTimeout, err := config.Duration("AMQP_CONNECT_TIMEOUT", 10*time.Second)
	if err != nil {
		return Config{}, err
	}

	declareTopology, err := config.Bool("AMQP_DECLARE_TOPOLOGY", false)
	if err != nil {
		return Config{}, err
	}

	return Config{
		URL:             config.String("AMQP_URL", ""),
		Queue:           config.String("AMQP_QUEUE", ""),
		Exchange:        config.String("AMQP_EXCHANGE", ""),
		ExchangeType:    config.String("AMQP_EXCHANGE_TYPE", "topic"),
		RoutingKey:      config.String("AMQP_ROUTING_KEY", ""),
		ConsumerTag:     config.String("SERVICE_NAME", "event-worker"),
		Prefetch:        prefetch,
		Heartbeat:       heartbeat,
		ReconnectDelay:  reconnectDelay,
		ConnectTimeout:  connectTimeout,
		DeclareTopology: declareTopology,
	}, nil
}

func (c Config) Validate() error {
	if c.URL == "" || c.Queue == "" {
		return fmt.Errorf("%w: url and queue are required", ErrInvalidConfig)
	}

	if _, err := amqp091.ParseURI(c.URL); err != nil {
		return fmt.Errorf("%w: url is not a valid amqp uri", ErrInvalidConfig)
	}

	if c.Prefetch < 1 || c.Heartbeat <= 0 || c.ReconnectDelay <= 0 || c.ConnectTimeout <= 0 {
		return fmt.Errorf("%w: prefetch, heartbeat, reconnect delay and connect timeout must be positive", ErrInvalidConfig)
	}

	if _, ok := exchangeTypes[c.ExchangeType]; c.Exchange != "" && !ok {
		return fmt.Errorf("%w: exchange type %q", ErrInvalidConfig, c.ExchangeType)
	}

	return nil
}

func (c Config) RetryQueue() string {
	return c.Queue + ".retry"
}

func (c Config) DeadLetterQueue() string {
	return c.Queue + ".dlq"
}

func (c Config) bindingKey() string {
	if c.RoutingKey != "" {
		return c.RoutingKey
	}

	return c.Queue
}
