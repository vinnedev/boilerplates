package kafka

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode"

	"github.com/vinnedev/boilerplates/go/event-worker/config"
)

var ErrInvalidConfig = errors.New("invalid kafka config")

const (
	maxTopicLength      = 249
	maxIdentifierLength = 255
	minInterval         = 10 * time.Millisecond
	saslPlain           = "PLAIN"
)

type Config struct {
	Brokers          []string
	Topic            string
	RetryTopic       string
	DeadLetterTopic  string
	GroupID          string
	ClientID         string
	MaxInFlight      int
	CommitInterval   time.Duration
	SettleTimeout    time.Duration
	ReconnectDelay   time.Duration
	MaxRetryDelay    time.Duration
	AutoCreateTopics bool
	TLS              bool
	SASLMechanism    string
	SASLUsername     string
	SASLPassword     string
}

func DefaultConfig() (Config, error) {
	concurrency, err := config.Int("WORKER_CONCURRENCY", 4)
	if err != nil {
		return Config{}, err
	}

	maxInFlight, err := config.Int("KAFKA_MAX_IN_FLIGHT", concurrency)
	if err != nil {
		return Config{}, err
	}

	commitInterval, err := config.Duration("KAFKA_COMMIT_INTERVAL", time.Second)
	if err != nil {
		return Config{}, err
	}

	settleTimeout, err := config.Duration("WORKER_SETTLE_TIMEOUT", 10*time.Second)
	if err != nil {
		return Config{}, err
	}

	reconnectDelay, err := config.Duration("KAFKA_RECONNECT_DELAY", 5*time.Second)
	if err != nil {
		return Config{}, err
	}

	maxRetryDelay, err := config.Duration("RETRY_MAX_DELAY", 30*time.Second)
	if err != nil {
		return Config{}, err
	}

	autoCreateTopics, err := config.Bool("KAFKA_AUTO_CREATE_TOPICS", false)
	if err != nil {
		return Config{}, err
	}

	useTLS, err := config.Bool("KAFKA_TLS", false)
	if err != nil {
		return Config{}, err
	}

	service := config.String("SERVICE_NAME", "event-worker")
	topic := config.String("KAFKA_TOPIC", "")

	return Config{
		Brokers:          splitBrokers(config.String("KAFKA_BROKERS", "")),
		Topic:            topic,
		RetryTopic:       config.String("KAFKA_RETRY_TOPIC", topic+".retry"),
		DeadLetterTopic:  config.String("KAFKA_DLQ_TOPIC", topic+".dlq"),
		GroupID:          config.String("KAFKA_GROUP_ID", service),
		ClientID:         service,
		MaxInFlight:      maxInFlight,
		CommitInterval:   commitInterval,
		SettleTimeout:    settleTimeout,
		ReconnectDelay:   reconnectDelay,
		MaxRetryDelay:    maxRetryDelay,
		AutoCreateTopics: autoCreateTopics,
		TLS:              useTLS,
		SASLMechanism:    strings.ToUpper(config.String("KAFKA_SASL_MECHANISM", "")),
		SASLUsername:     config.String("KAFKA_SASL_USERNAME", ""),
		SASLPassword:     config.String("KAFKA_SASL_PASSWORD", ""),
	}, nil
}

func (c Config) Validate() error {
	if err := c.validateBrokers(); err != nil {
		return err
	}

	if err := c.validateTopics(); err != nil {
		return err
	}

	if !validIdentifier(c.GroupID) || !validIdentifier(c.ClientID) {
		return fmt.Errorf("%w: group id and client id are required and limited to %d bytes", ErrInvalidConfig, maxIdentifierLength)
	}

	if c.MaxInFlight < 1 {
		return fmt.Errorf("%w: max in flight must be positive", ErrInvalidConfig)
	}

	if min(c.CommitInterval, c.SettleTimeout, c.ReconnectDelay, c.MaxRetryDelay) < minInterval {
		return fmt.Errorf("%w: commit interval, settle timeout, reconnect delay and max retry delay must be at least %s", ErrInvalidConfig, minInterval)
	}

	return c.validateSASL()
}

func (c Config) LogValue() slog.Value {
	return slog.GroupValue(
		slog.Int("brokers", len(c.Brokers)),
		slog.String("topic", c.Topic),
		slog.String("retry_topic", c.RetryTopic),
		slog.String("dead_letter_topic", c.DeadLetterTopic),
		slog.String("group", c.GroupID),
		slog.Bool("tls", c.TLS),
		slog.String("sasl_mechanism", c.SASLMechanism),
	)
}

func (c Config) validateBrokers() error {
	if len(c.Brokers) == 0 {
		return fmt.Errorf("%w: at least one broker is required", ErrInvalidConfig)
	}

	for _, address := range c.Brokers {
		if address == "" || strings.Contains(address, "://") || strings.ContainsFunc(address, invalidBrokerRune) {
			return fmt.Errorf("%w: brokers must be host:port entries without scheme or credentials", ErrInvalidConfig)
		}
	}

	return nil
}

func (c Config) validateTopics() error {
	topics := []string{c.Topic, c.RetryTopic, c.DeadLetterTopic}
	seen := make(map[string]struct{}, len(topics))

	for _, topic := range topics {
		if !validTopic(topic) {
			return fmt.Errorf("%w: topic, retry topic and dead-letter topic must be valid Kafka topic names", ErrInvalidConfig)
		}

		if _, duplicated := seen[topic]; duplicated {
			return fmt.Errorf("%w: topic, retry topic and dead-letter topic must differ", ErrInvalidConfig)
		}

		seen[topic] = struct{}{}
	}

	return nil
}

func (c Config) validateSASL() error {
	if c.SASLMechanism == "" {
		if c.SASLUsername != "" || c.SASLPassword != "" {
			return fmt.Errorf("%w: sasl credentials need a sasl mechanism", ErrInvalidConfig)
		}

		return nil
	}

	if _, ok := saslMechanisms[c.SASLMechanism]; !ok {
		return fmt.Errorf("%w: sasl mechanism must be PLAIN, SCRAM-SHA-256 or SCRAM-SHA-512", ErrInvalidConfig)
	}

	if c.SASLUsername == "" || c.SASLPassword == "" {
		return fmt.Errorf("%w: sasl mechanism %s needs a username and a password", ErrInvalidConfig, c.SASLMechanism)
	}

	if c.SASLMechanism == saslPlain && !c.TLS {
		return fmt.Errorf("%w: sasl mechanism %s sends the password in clear text and needs tls", ErrInvalidConfig, saslPlain)
	}

	return nil
}

func splitBrokers(list string) []string {
	var brokers []string

	for address := range strings.SplitSeq(list, ",") {
		if trimmed := strings.TrimSpace(address); trimmed != "" {
			brokers = append(brokers, trimmed)
		}
	}

	return brokers
}

func validTopic(name string) bool {
	if name == "" || name == "." || name == ".." || len(name) > maxTopicLength {
		return false
	}

	return !strings.ContainsFunc(name, invalidTopicRune)
}

func validIdentifier(value string) bool {
	return value != "" && len(value) <= maxIdentifierLength && !strings.ContainsFunc(value, unicode.IsControl)
}

func invalidTopicRune(char rune) bool {
	if char > unicode.MaxASCII {
		return true
	}

	return !unicode.IsLetter(char) && !unicode.IsDigit(char) && !strings.ContainsRune("._-", char)
}

func invalidBrokerRune(char rune) bool {
	return char == '@' || char == '/' || unicode.IsSpace(char) || unicode.IsControl(char)
}
