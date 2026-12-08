package kafka_test

import (
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
)

func TestRestartRedeliversFromTheFirstUnsettledOffset(t *testing.T) {
	requireBroker(t)

	const sentinel = `{"n":"published after the restart"}`

	bodies := []string{`{"n":1}`, `{"n":2}`, `{"n":3}`}

	tests := []struct {
		name  string
		acked []int
		want  []string
	}{
		{name: "acked_head_is_not_redelivered", acked: []int{0}, want: []string{`{"n":2}`, `{"n":3}`}},
		{name: "acked_tail_waits_for_the_unsettled_head", acked: []int{1, 2}, want: bodies},
		{name: "ack_out_of_order_commits_the_contiguous_prefix", acked: []int{2, 0}, want: []string{`{"n":2}`, `{"n":3}`}},
		{name: "everything_acked", acked: []int{0, 1, 2}, want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := testConfig(t, 1)
			first, publisher := newPair(t, cfg)
			initial := startStream(t, first)

			for _, body := range bodies {
				publish(t, publisher, broker.Message{Body: []byte(body)})
			}

			received := make([]broker.Delivery, 0, len(bodies))

			for range bodies {
				received = append(received, initial.next(t))
			}

			for _, index := range tt.acked {
				ack(t, received[index])
			}

			initial.stop(t)

			if err := first.Close(); err != nil {
				t.Fatalf("Close() error = %v, want nil", err)
			}

			publish(t, publisher, broker.Message{Body: []byte(sentinel)})

			restarted := startStream(t, newSubscriber(t, cfg))

			want := append(slices.Clone(tt.want), sentinel)

			var got []string

			for range want {
				redelivered := restarted.next(t)
				got = append(got, string(redelivered.Message().Body))

				ack(t, redelivered)
			}

			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("deliveries after restart mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestSettleAfterCloseReportsTheLostAssignment(t *testing.T) {
	requireBroker(t)

	cfg := testConfig(t, 1)
	subscriber, publisher := newPair(t, cfg)
	deliveries := startStream(t, subscriber)

	publish(t, publisher, broker.Message{Body: []byte(`{"n":1}`)})

	inFlight := deliveries.next(t)

	deliveries.stop(t)

	if err := subscriber.Close(); err != nil {
		t.Fatalf("Close() error = %v, want nil", err)
	}

	if err := inFlight.Ack(t.Context()); err == nil {
		t.Error("Ack() after Close() = nil, want an error because the offset can no longer be committed")
	}
}
