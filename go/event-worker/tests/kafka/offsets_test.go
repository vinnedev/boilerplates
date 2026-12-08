package kafka_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker/kafka"
)

func TestOffsetTrackerCommitsOnlyContiguousOffsets(t *testing.T) {
	partition := kafka.TopicPartition{Topic: "events", Partition: 3}

	type step struct {
		complete int64
		want     map[kafka.TopicPartition]kafka.Position
	}

	tests := []struct {
		name    string
		tracked []int64
		steps   []step
	}{
		{
			name:    "in_order",
			tracked: []int64{0, 1, 2},
			steps: []step{
				{complete: 0, want: positions(partition, 1)},
				{complete: 1, want: positions(partition, 2)},
				{complete: 2, want: positions(partition, 3)},
			},
		},
		{
			name:    "out_of_order_waits_for_the_lowest_unfinished",
			tracked: []int64{0, 1, 2, 3, 4},
			steps: []step{
				{complete: 2, want: map[kafka.TopicPartition]kafka.Position{}},
				{complete: 4, want: map[kafka.TopicPartition]kafka.Position{}},
				{complete: 1, want: map[kafka.TopicPartition]kafka.Position{}},
				{complete: 0, want: positions(partition, 3)},
				{complete: 3, want: positions(partition, 5)},
			},
		},
		{
			name:    "reverse_order",
			tracked: []int64{7, 8, 9},
			steps: []step{
				{complete: 9, want: map[kafka.TopicPartition]kafka.Position{}},
				{complete: 8, want: map[kafka.TopicPartition]kafka.Position{}},
				{complete: 7, want: positions(partition, 10)},
			},
		},
		{
			name:    "gaps_between_offsets",
			tracked: []int64{10, 15, 21},
			steps: []step{
				{complete: 15, want: map[kafka.TopicPartition]kafka.Position{}},
				{complete: 10, want: positions(partition, 21)},
				{complete: 21, want: positions(partition, 22)},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tracker := kafka.NewOffsetTracker()
			tickets := make(map[int64]kafka.Ticket, len(tt.tracked))

			for _, offset := range tt.tracked {
				tickets[offset] = tracker.Track(partition, offset, 1)
			}

			for _, current := range tt.steps {
				if !tracker.Complete(tickets[current.complete]) {
					t.Fatalf("Complete(%d) = false, want true", current.complete)
				}

				if diff := cmp.Diff(current.want, tracker.Uncommitted()); diff != "" {
					t.Errorf("Uncommitted() after Complete(%d) mismatch (-want +got):\n%s", current.complete, diff)
				}
			}
		})
	}
}

func TestOffsetTrackerCommittedSuppressesRepeatedCommits(t *testing.T) {
	partition := kafka.TopicPartition{Topic: "events", Partition: 0}
	tracker := kafka.NewOffsetTracker()

	first := tracker.Track(partition, 4, 1)
	second := tracker.Track(partition, 5, 1)

	tracker.Complete(first)

	pending := tracker.Uncommitted()
	if diff := cmp.Diff(positions(partition, 5), pending); diff != "" {
		t.Fatalf("Uncommitted() mismatch (-want +got):\n%s", diff)
	}

	tracker.Committed(pending)

	if got := tracker.Uncommitted(); len(got) != 0 {
		t.Errorf("Uncommitted() after Committed() = %v, want empty", got)
	}

	tracker.Complete(second)

	if diff := cmp.Diff(positions(partition, 6), tracker.Uncommitted()); diff != "" {
		t.Errorf("Uncommitted() after the next Complete() mismatch (-want +got):\n%s", diff)
	}
}

func TestOffsetTrackerCompleteRejectsUnknownTickets(t *testing.T) {
	partition := kafka.TopicPartition{Topic: "events", Partition: 0}

	tests := []struct {
		name    string
		prepare func(tracker *kafka.OffsetTracker, ticket kafka.Ticket)
	}{
		{name: "completed_twice", prepare: func(tracker *kafka.OffsetTracker, ticket kafka.Ticket) { tracker.Complete(ticket) }},
		{name: "forgotten", prepare: func(tracker *kafka.OffsetTracker, ticket kafka.Ticket) { tracker.Forget(ticket) }},
		{name: "revoked", prepare: func(tracker *kafka.OffsetTracker, _ kafka.Ticket) { tracker.Revoke(partition) }},
		{
			name: "revoked_then_tracked_again",
			prepare: func(tracker *kafka.OffsetTracker, ticket kafka.Ticket) {
				tracker.Revoke(partition)
				tracker.Track(partition, ticket.Offset, 1)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tracker := kafka.NewOffsetTracker()
			ticket := tracker.Track(partition, 8, 1)

			tt.prepare(tracker, ticket)

			if tracker.Owns(ticket) {
				t.Errorf("Owns(%+v) = true, want false", ticket)
			}

			if tracker.Complete(ticket) {
				t.Errorf("Complete(%+v) = true, want false", ticket)
			}
		})
	}
}

func TestOffsetTrackerStaleTicketLeavesNewAssignmentUntouched(t *testing.T) {
	partition := kafka.TopicPartition{Topic: "events", Partition: 0}
	tracker := kafka.NewOffsetTracker()

	stale := tracker.Track(partition, 8, 1)

	tracker.Revoke(partition)

	current := tracker.Track(partition, 8, 1)
	tracker.Track(partition, 9, 1)

	if tracker.Complete(stale) {
		t.Fatal("Complete(stale ticket) = true, want false")
	}

	if got := tracker.Uncommitted(); len(got) != 0 {
		t.Errorf("Uncommitted() after a stale Complete() = %v, want empty", got)
	}

	if !tracker.Complete(current) {
		t.Fatal("Complete(current ticket) = false, want true")
	}

	if diff := cmp.Diff(positions(partition, 9), tracker.Uncommitted()); diff != "" {
		t.Errorf("Uncommitted() mismatch (-want +got):\n%s", diff)
	}
}

func TestOffsetTrackerForgetKeepsThePositionBehindTheRecord(t *testing.T) {
	partition := kafka.TopicPartition{Topic: "events", Partition: 0}
	tracker := kafka.NewOffsetTracker()

	first := tracker.Track(partition, 5, 1)
	abandoned := tracker.Track(partition, 6, 1)

	if !tracker.Forget(abandoned) {
		t.Fatal("Forget() = false, want true")
	}

	tracker.Complete(first)

	if diff := cmp.Diff(positions(partition, 6), tracker.Uncommitted()); diff != "" {
		t.Errorf("Uncommitted() after Forget() mismatch (-want +got):\n%s", diff)
	}
}

func TestOffsetTrackerDrain(t *testing.T) {
	busy := kafka.TopicPartition{Topic: "events", Partition: 0}
	idle := kafka.TopicPartition{Topic: "events", Partition: 1}

	t.Run("returns_once_the_partition_settles", func(t *testing.T) {
		tracker := kafka.NewOffsetTracker()
		ticket := tracker.Track(busy, 1, 1)
		drained := make(chan bool, 1)

		go func() {
			drained <- tracker.Drain(context.WithoutCancel(t.Context()), busy)
		}()

		tracker.Complete(ticket)

		select {
		case got := <-drained:
			if !got {
				t.Error("Drain() = false, want true")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("Drain() did not return within 5s after Complete()")
		}
	})

	t.Run("ignores_other_partitions", func(t *testing.T) {
		tracker := kafka.NewOffsetTracker()
		tracker.Track(busy, 1, 1)

		if !tracker.Drain(t.Context(), idle) {
			t.Error("Drain(idle partition) = false, want true")
		}
	})

	t.Run("gives_up_when_the_context_ends", func(t *testing.T) {
		tracker := kafka.NewOffsetTracker()
		tracker.Track(busy, 1, 1)

		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
		defer cancel()

		if tracker.Drain(ctx, busy) {
			t.Error("Drain() with an unfinished offset = true, want false")
		}
	})
}

func positions(partition kafka.TopicPartition, offset int64) map[kafka.TopicPartition]kafka.Position {
	return map[kafka.TopicPartition]kafka.Position{
		partition: {Offset: offset, LeaderEpoch: 1},
	}
}
