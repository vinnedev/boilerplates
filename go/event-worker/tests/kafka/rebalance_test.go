package kafka_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
)

const stalePrefix = "before-rebalance"

func TestRevokedPartitionsCommitWhatWasAcked(t *testing.T) {
	requireBroker(t)

	cfg := testConfig(t, 2)
	cfg.CommitInterval = time.Hour

	first := startStream(t, newSubscriber(t, cfg))

	produceRaw(t, everyPartition(stalePrefix, cfg.Topic, cfg.RetryTopic)...)

	for range 4 {
		ack(t, first.next(t))
	}

	second := startStream(t, newSubscriber(t, cfg))
	deadline := time.Now().Add(deliveryWait)

	for round := 0; ; round++ {
		produceRaw(t, everyPartition(fmt.Sprintf("round-%d", round), cfg.Topic, cfg.RetryTopic)...)

		if moved := collect(t, first, second, 4); moved > 0 {
			return
		}

		if time.Now().After(deadline) {
			t.Fatalf("second subscriber received nothing within %v, want part of the assignment", deliveryWait)
		}
	}
}

func everyPartition(prefix string, topics ...string) []*kgo.Record {
	var records []*kgo.Record

	for _, topic := range topics {
		for partition := range int32(2) {
			records = append(records, &kgo.Record{
				Topic:     topic,
				Partition: partition,
				Value:     fmt.Appendf(nil, "%s/%s/%d", prefix, topic, partition),
			})
		}
	}

	return records
}

func collect(t *testing.T, first, second *stream, count int) int {
	t.Helper()

	moved := 0

	for range count {
		var received broker.Delivery

		select {
		case received = <-first.deliveries:
		case received = <-second.deliveries:
			moved++

			if body := string(received.Message().Body); strings.HasPrefix(body, stalePrefix) {
				t.Errorf("new owner received %s, want it committed by the revoked owner", body)
			}
		case <-time.After(deliveryWait):
			t.Fatalf("no delivery within %v", deliveryWait)
		}

		if err := received.Ack(t.Context()); err != nil {
			t.Logf("Ack() of %s during the rebalance: %v", received.Message().ID, err)
		}
	}

	return moved
}
