package push_test

import (
	"testing"
	"time"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
	"github.com/vinnedev/boilerplates/go/event-worker/tests/testbroker"
)

func TestContract(t *testing.T) {
	testbroker.Run(t, testbroker.Suite{
		RetryDelay: time.Second,
		Timeout:    5 * time.Second,
		New: func(t *testing.T) (broker.Subscriber, broker.Publisher) {
			cfg := testConfig()
			cfg.WaitTimeout = 3 * time.Second

			subscriber, server := newSubscriber(t, cfg)

			return subscriber, newBridge(t, server, cfg.Path)
		},
	})
}
