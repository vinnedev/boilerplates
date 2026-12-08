package kafka_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
)

func TestSameKeyIsNeverInFlightTwice(t *testing.T) {
	requireBroker(t)

	subscriber, publisher := newPair(t, testConfig(t, 1))
	deliveries := startStream(t, subscriber)

	for _, body := range []string{"first", "second"} {
		publish(t, publisher, broker.Message{Key: "sku-1", Body: []byte(body)})
	}

	publish(t, publisher, broker.Message{Key: "sku-2", Body: []byte("other")})

	first := deliveries.next(t)
	if got := string(first.Message().Body); got != "first" {
		t.Fatalf("first delivery body = %s, want first", got)
	}

	deliveries.expectSilence(t)
	ack(t, first)

	var got []string

	for range 2 {
		received := deliveries.next(t)
		got = append(got, received.Message().Key+"/"+string(received.Message().Body))
	}

	if diff := cmp.Diff([]string{"sku-1/second", "sku-2/other"}, got); diff != "" {
		t.Errorf("deliveries after the key was released mismatch (-want +got):\n%s", diff)
	}
}

func TestKeyIsReleasedByEverySettlement(t *testing.T) {
	requireBroker(t)

	tests := []struct {
		name   string
		settle func(t *testing.T, received broker.Delivery) error
		want   []string
	}{
		{
			name:   "retry",
			settle: func(t *testing.T, received broker.Delivery) error { return received.Retry(t.Context(), 0) },
			want:   []string{"second", "first"},
		},
		{
			name: "dead_letter",
			settle: func(t *testing.T, received broker.Delivery) error {
				return received.DeadLetter(t.Context(), "contract")
			},
			want: []string{"second"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			subscriber, publisher := newPair(t, testConfig(t, 1))
			deliveries := startStream(t, subscriber)

			for _, body := range []string{"first", "second"} {
				publish(t, publisher, broker.Message{Key: "sku-1", Body: []byte(body)})
			}

			if err := tt.settle(t, deliveries.next(t)); err != nil {
				t.Fatalf("settle error = %v, want nil", err)
			}

			var got []string

			for range tt.want {
				received := deliveries.next(t)
				got = append(got, string(received.Message().Body))

				ack(t, received)
			}

			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("deliveries after the settlement mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestMessagesWithoutKeyRunInParallel(t *testing.T) {
	requireBroker(t)

	subscriber, publisher := newPair(t, testConfig(t, 1))
	deliveries := startStream(t, subscriber)
	bodies := []string{"one", "two", "three"}

	for _, body := range bodies {
		publish(t, publisher, broker.Message{Body: []byte(body)})
	}

	var got []string

	for range bodies {
		got = append(got, string(deliveries.next(t).Message().Body))
	}

	if diff := cmp.Diff(bodies, got); diff != "" {
		t.Errorf("unsettled deliveries mismatch (-want +got):\n%s", diff)
	}
}
