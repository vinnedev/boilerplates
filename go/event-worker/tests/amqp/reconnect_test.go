package amqp_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
	"github.com/vinnedev/boilerplates/go/event-worker/services/broker/amqp"
)

func TestSubscriberReconnectsAfterConnectionLoss(t *testing.T) {
	requireBroker(t)

	relay := startProxy(t, brokerAddress)

	direct := testConfig(t, brokerAddress)
	throughProxy := direct
	throughProxy.URL = brokerURL(relay.address())

	subscriber, err := amqp.NewSubscriber(throughProxy, quietLogger())
	if err != nil {
		t.Fatalf("NewSubscriber() error = %v, want nil", err)
	}

	publisher, err := amqp.NewPublisher(direct)
	if err != nil {
		t.Fatalf("NewPublisher() error = %v, want nil", err)
	}

	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	deliveries := make(chan broker.Delivery)
	finished := make(chan error, 1)

	go func() {
		finished <- subscriber.Subscribe(ctx, deliveries)
	}()

	t.Cleanup(func() {
		cancel()

		if err := <-finished; err != nil {
			t.Errorf("Subscribe() error = %v, want nil", err)
		}

		_ = subscriber.Close()
		_ = publisher.Close()
	})

	for _, body := range []string{`{"n":1}`, `{"n":2}`} {
		if err := publisher.Publish(t.Context(), broker.Message{Body: []byte(body)}); err != nil {
			t.Fatalf("Publish() error = %v, want nil", err)
		}

		awaitBody(t, deliveries, []byte(body))
		relay.drop()
	}
}

func awaitBody(t *testing.T, deliveries <-chan broker.Delivery, want []byte) {
	t.Helper()

	deadline := time.After(20 * time.Second)

	for {
		select {
		case received := <-deliveries:
			matched := bytes.Equal(received.Message().Body, want)

			if err := received.Ack(t.Context()); err != nil && matched {
				t.Errorf("Ack() error = %v, want nil", err)
			}

			if matched {
				return
			}
		case <-deadline:
			t.Fatalf("no delivery of %s within 20s", want)
		}
	}
}
