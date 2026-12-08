package sqs_test

import (
	"testing"
	"time"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
	"github.com/vinnedev/boilerplates/go/event-worker/tests/testbroker"
)

func TestContract(t *testing.T) {
	requireEmulator(t)

	testbroker.Run(t, testbroker.Suite{
		RetryDelay: time.Second,
		Timeout:    15 * time.Second,
		New: func(t *testing.T) (broker.Subscriber, broker.Publisher) {
			return newPair(t, testConfig(t, false))
		},
	})
}
