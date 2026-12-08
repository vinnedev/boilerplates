package amqp

import (
	"fmt"

	amqp091 "github.com/rabbitmq/amqp091-go"
)

var topologyModes = map[bool]func(*amqp091.Channel, Config) error{
	true:  declareTopology,
	false: verifyTopology,
}

func prepareTopology(connection *amqp091.Connection, cfg Config) error {
	channel, err := connection.Channel()
	if err != nil {
		return fmt.Errorf("open topology channel: %w", err)
	}

	if err := topologyModes[cfg.DeclareTopology](channel, cfg); err != nil {
		return err
	}

	if err := channel.Close(); err != nil {
		return fmt.Errorf("close topology channel: %w", err)
	}

	return nil
}

func verifyTopology(channel *amqp091.Channel, cfg Config) error {
	for _, queue := range []string{cfg.Queue, cfg.RetryQueue(), cfg.DeadLetterQueue()} {
		if _, err := channel.QueueDeclarePassive(queue, true, false, false, false, nil); err != nil {
			return fmt.Errorf("verify queue %q: %w", queue, err)
		}
	}

	if cfg.Exchange == "" {
		return nil
	}

	if err := channel.ExchangeDeclarePassive(cfg.Exchange, cfg.ExchangeType, true, false, false, false, nil); err != nil {
		return fmt.Errorf("verify exchange %q: %w", cfg.Exchange, err)
	}

	return nil
}

func declareTopology(channel *amqp091.Channel, cfg Config) error {
	if _, err := channel.QueueDeclare(cfg.Queue, true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare queue %q: %w", cfg.Queue, err)
	}

	retryArguments := amqp091.Table{
		"x-dead-letter-exchange":    "",
		"x-dead-letter-routing-key": cfg.Queue,
	}

	if _, err := channel.QueueDeclare(cfg.RetryQueue(), true, false, false, false, retryArguments); err != nil {
		return fmt.Errorf("declare retry queue %q: %w", cfg.RetryQueue(), err)
	}

	if _, err := channel.QueueDeclare(cfg.DeadLetterQueue(), true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare dead-letter queue %q: %w", cfg.DeadLetterQueue(), err)
	}

	if cfg.Exchange == "" {
		return nil
	}

	if err := channel.ExchangeDeclare(cfg.Exchange, cfg.ExchangeType, true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare exchange %q: %w", cfg.Exchange, err)
	}

	if err := channel.QueueBind(cfg.Queue, cfg.bindingKey(), cfg.Exchange, false, nil); err != nil {
		return fmt.Errorf("bind queue %q to %q: %w", cfg.Queue, cfg.Exchange, err)
	}

	return nil
}
