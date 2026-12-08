package amqp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	amqp091 "github.com/rabbitmq/amqp091-go"
)

var (
	ErrNotConfirmed = errors.New("publish not confirmed by broker")
	ErrUnroutable   = errors.New("publish returned by broker as unroutable")
)

type session struct {
	connection *amqp091.Connection
	consume    *amqp091.Channel
	publish    *amqp091.Channel
	publishing sync.Mutex
	returns    chan amqp091.Return
}

func dial(ctx context.Context, cfg Config) (*session, error) {
	connection, err := amqp091.DialConfig(cfg.URL, amqp091.Config{
		Heartbeat: cfg.Heartbeat,
		Dial:      dialer(ctx, cfg.ConnectTimeout),
	})
	if err != nil {
		return nil, fmt.Errorf("dial amqp: %w", err)
	}

	current, err := open(connection, cfg)
	if err != nil {
		_ = connection.Close()

		return nil, err
	}

	return current, nil
}

func dialer(ctx context.Context, timeout time.Duration) func(network, address string) (net.Conn, error) {
	return func(network, address string) (net.Conn, error) {
		dialCtx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()

		var netDialer net.Dialer

		connection, err := netDialer.DialContext(dialCtx, network, address)
		if err != nil {
			return nil, err
		}

		deadline, _ := dialCtx.Deadline()

		if err := connection.SetDeadline(deadline); err != nil {
			_ = connection.Close()

			return nil, err
		}

		return connection, nil
	}
}

func open(connection *amqp091.Connection, cfg Config) (*session, error) {
	if err := prepareTopology(connection, cfg); err != nil {
		return nil, err
	}

	consume, err := connection.Channel()
	if err != nil {
		return nil, fmt.Errorf("open consume channel: %w", err)
	}

	publish, err := connection.Channel()
	if err != nil {
		return nil, fmt.Errorf("open publish channel: %w", err)
	}

	if err := publish.Confirm(false); err != nil {
		return nil, fmt.Errorf("enable publisher confirms: %w", err)
	}

	current := &session{
		connection: connection,
		consume:    consume,
		publish:    publish,
		returns:    publish.NotifyReturn(make(chan amqp091.Return, 1)),
	}

	return current, nil
}

func (s *session) publishConfirmed(ctx context.Context, exchange, key string, publishing amqp091.Publishing) error {
	s.publishing.Lock()
	defer s.publishing.Unlock()

	s.returned()

	confirmation, err := s.publish.PublishWithDeferredConfirmWithContext(ctx, exchange, key, true, false, publishing)
	if err != nil {
		return fmt.Errorf("publish to %q/%q: %w", exchange, key, err)
	}

	unroutable, err := s.await(ctx, confirmation)
	if err != nil {
		return fmt.Errorf("await confirm for %q/%q: %w", exchange, key, err)
	}

	if unroutable {
		return fmt.Errorf("%w: %q/%q", ErrUnroutable, exchange, key)
	}

	if !confirmation.Acked() {
		return fmt.Errorf("%w: %q/%q", ErrNotConfirmed, exchange, key)
	}

	return nil
}

func (s *session) await(ctx context.Context, confirmation *amqp091.DeferredConfirmation) (bool, error) {
	returns := s.returns
	unroutable := false

	for {
		select {
		case _, received := <-returns:
			if !received {
				returns = nil

				continue
			}

			unroutable = true
		case <-confirmation.Done():
			return s.returned() || unroutable, nil
		case <-ctx.Done():
			return false, ctx.Err()
		}
	}
}

func (s *session) returned() bool {
	found := false

	for {
		select {
		case _, received := <-s.returns:
			if !received {
				return found
			}

			found = true
		default:
			return found
		}
	}
}

func (s *session) closed() bool {
	return s.connection.IsClosed() || s.consume.IsClosed() || s.publish.IsClosed()
}

func (s *session) close() error {
	if s.connection.IsClosed() {
		return nil
	}

	if err := s.connection.Close(); err != nil && !errors.Is(err, amqp091.ErrClosed) {
		return fmt.Errorf("close amqp connection: %w", err)
	}

	return nil
}
