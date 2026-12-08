package amqp_test

import (
	"testing"
	"time"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
	"github.com/vinnedev/boilerplates/go/event-worker/services/broker/amqp"
	"github.com/vinnedev/boilerplates/go/event-worker/tests/testbroker"
)

func newPair(t *testing.T, cfg amqp.Config) (*amqp.Subscriber, *amqp.Publisher) {
	t.Helper()

	subscriber, err := amqp.NewSubscriber(cfg, quietLogger())
	if err != nil {
		t.Fatalf("NewSubscriber() error = %v, want nil", err)
	}

	publisher, err := amqp.NewPublisher(cfg)
	if err != nil {
		t.Fatalf("NewPublisher() error = %v, want nil", err)
	}

	t.Cleanup(func() {
		_ = subscriber.Close()
		_ = publisher.Close()
	})

	return subscriber, publisher
}

func TestContract(t *testing.T) {
	requireBroker(t)

	testbroker.Run(t, testbroker.Suite{
		RetryDelay: 300 * time.Millisecond,
		New: func(t *testing.T) (broker.Subscriber, broker.Publisher) {
			return newPair(t, testConfig(t, brokerAddress))
		},
	})
}
