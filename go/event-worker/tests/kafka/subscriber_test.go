package kafka_test

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
	"github.com/vinnedev/boilerplates/go/event-worker/services/broker/kafka"
)

func TestPingReportsTheBrokerConnection(t *testing.T) {
	requireBroker(t)

	subscriber := newSubscriber(t, testConfig(t, 1))

	if err := subscriber.Ping(t.Context()); err != nil {
		t.Fatalf("Ping() error = %v, want nil", err)
	}

	if err := subscriber.Close(); err != nil {
		t.Fatalf("Close() error = %v, want nil", err)
	}

	if err := subscriber.Ping(t.Context()); err == nil {
		t.Error("Ping() after Close() = nil, want an error")
	}

	if err := subscriber.Close(); err != nil {
		t.Errorf("second Close() error = %v, want nil", err)
	}
}

func TestPingHonorsTheContext(t *testing.T) {
	tests := []struct {
		name    string
		address func(t *testing.T) string
	}{
		{name: "refused_connection", address: func(*testing.T) string { return "127.0.0.1:1" }},
		{name: "silent_broker", address: silentListener},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validConfig()
			cfg.Brokers = []string{tt.address(t)}

			subscriber, err := kafka.NewSubscriber(cfg, quietLogger())
			if err != nil {
				t.Fatalf("NewSubscriber() error = %v, want nil", err)
			}

			t.Cleanup(func() { _ = subscriber.Close() })

			ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
			defer cancel()

			started := time.Now()

			if err := subscriber.Ping(ctx); err == nil {
				t.Error("Ping() without a responding broker = nil, want an error")
			}

			if elapsed := time.Since(started); elapsed > 3*time.Second {
				t.Errorf("Ping() returned after %v, want it bounded by the 300ms context", elapsed)
			}
		})
	}
}

func silentListener(t *testing.T) string {
	t.Helper()

	var listenConfig net.ListenConfig

	listener, err := listenConfig.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	var accepting sync.WaitGroup

	accepting.Go(func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}

			t.Cleanup(func() { _ = connection.Close() })
		}
	})

	t.Cleanup(func() {
		_ = listener.Close()

		accepting.Wait()
	})

	return listener.Addr().String()
}

func TestSubscribeRejectsConcurrentAndClosedUse(t *testing.T) {
	requireBroker(t)

	subscriber, publisher := newPair(t, testConfig(t, 1))
	running := startStream(t, subscriber)

	publish(t, publisher, broker.Message{Body: []byte(`{"n":1}`)})
	ack(t, running.next(t))

	if err := subscriber.Subscribe(t.Context(), make(chan broker.Delivery)); !errors.Is(err, kafka.ErrSubscribed) {
		t.Errorf("second Subscribe() error = %v, want %v", err, kafka.ErrSubscribed)
	}

	running.stop(t)

	if err := subscriber.Close(); err != nil {
		t.Fatalf("Close() error = %v, want nil", err)
	}

	if err := subscriber.Subscribe(t.Context(), make(chan broker.Delivery)); !errors.Is(err, kafka.ErrClosed) {
		t.Errorf("Subscribe() after Close() error = %v, want %v", err, kafka.ErrClosed)
	}
}

func TestSubscribeAgainKeepsUnsettledDeliveriesSettleable(t *testing.T) {
	requireBroker(t)

	cfg := testConfig(t, 1)
	subscriber, publisher := newPair(t, cfg)
	first := startStream(t, subscriber)

	publish(t, publisher, broker.Message{Body: []byte(`{"n":1}`)})

	inFlight := first.next(t)

	first.stop(t)

	second := startStream(t, subscriber)

	publish(t, publisher, broker.Message{Body: []byte(`{"n":2}`)})

	following := second.next(t)
	if got, want := string(following.Message().Body), `{"n":2}`; got != want {
		t.Errorf("delivery on the second Subscribe() has body %s, want %s", got, want)
	}

	ack(t, following)
	ack(t, inFlight)
	second.stop(t)

	if err := subscriber.Close(); err != nil {
		t.Fatalf("Close() error = %v, want nil", err)
	}

	publish(t, publisher, broker.Message{Body: []byte(`{"n":3}`)})

	restarted := startStream(t, newSubscriber(t, cfg)).next(t)
	if got, want := string(restarted.Message().Body), `{"n":3}`; got != want {
		t.Errorf("first delivery after the restart has body %s, want %s because the earlier ones were acked", got, want)
	}
}
