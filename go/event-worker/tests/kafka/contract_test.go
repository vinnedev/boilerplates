package kafka_test

import (
	"testing"
	"time"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
	"github.com/vinnedev/boilerplates/go/event-worker/tests/testbroker"
)

func TestContract(t *testing.T) {
	requireBroker(t)

	testbroker.Run(t, testbroker.Suite{
		RetryDelay: 300 * time.Millisecond,
		New: func(t *testing.T) (broker.Subscriber, broker.Publisher) {
			return newPair(t, testConfig(t, 1))
		},
	})
}
