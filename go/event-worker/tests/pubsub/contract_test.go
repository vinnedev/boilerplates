package pubsub_test

import (
	"testing"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
	"github.com/vinnedev/boilerplates/go/event-worker/tests/testbroker"
)

func TestContract(t *testing.T) {
	requireEmulator(t)

	testbroker.Run(t, testbroker.Suite{
		RetryDelay: 0,
		Timeout:    deliveryTimeout,
		New: func(t *testing.T) (broker.Subscriber, broker.Publisher) {
			return newPair(t, provision(t).config)
		},
	})
}
