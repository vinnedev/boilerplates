package kafka

import (
	"context"
	"slices"
	"sync"
)

type TopicPartition struct {
	Topic     string
	Partition int32
}

type Position struct {
	Offset      int64
	LeaderEpoch int32
}

type Ticket struct {
	Partition  TopicPartition
	Offset     int64
	generation uint64
}

type partitionOffsets struct {
	generation uint64
	pending    []Position
	next       Position
	committed  int64
}

func (p *partitionOffsets) position() Position {
	lowest := p.next

	for _, unfinished := range p.pending {
		if unfinished.Offset < lowest.Offset {
			lowest = unfinished
		}
	}

	return lowest
}

func (p *partitionOffsets) index(offset int64) int {
	return slices.IndexFunc(p.pending, func(unfinished Position) bool {
		return unfinished.Offset == offset
	})
}

type OffsetTracker struct {
	mu          sync.Mutex
	generations uint64
	partitions  map[TopicPartition]*partitionOffsets
	changed     chan struct{}
}

func NewOffsetTracker() *OffsetTracker {
	return &OffsetTracker{
		partitions: make(map[TopicPartition]*partitionOffsets),
		changed:    make(chan struct{}),
	}
}

func (t *OffsetTracker) Track(partition TopicPartition, offset int64, leaderEpoch int32) Ticket {
	t.mu.Lock()
	defer t.mu.Unlock()

	offsets, ok := t.partitions[partition]
	if !ok {
		t.generations++
		offsets = &partitionOffsets{generation: t.generations, committed: offset}
		t.partitions[partition] = offsets
	}

	offsets.pending = append(offsets.pending, Position{Offset: offset, LeaderEpoch: leaderEpoch})
	offsets.next = Position{Offset: offset + 1, LeaderEpoch: leaderEpoch}

	return Ticket{Partition: partition, Offset: offset, generation: offsets.generation}
}

func (t *OffsetTracker) Complete(ticket Ticket) bool {
	t.mu.Lock()
	defer t.mu.Unlock()

	offsets, index := t.find(ticket)
	if index < 0 {
		return false
	}

	offsets.pending = slices.Delete(offsets.pending, index, index+1)

	t.notify()

	return true
}

func (t *OffsetTracker) Forget(ticket Ticket) bool {
	t.mu.Lock()
	defer t.mu.Unlock()

	offsets, index := t.find(ticket)
	if index < 0 {
		return false
	}

	offsets.next = offsets.pending[index]
	offsets.pending = slices.Delete(offsets.pending, index, index+1)

	t.notify()

	return true
}

func (t *OffsetTracker) Owns(ticket Ticket) bool {
	t.mu.Lock()
	defer t.mu.Unlock()

	_, index := t.find(ticket)

	return index >= 0
}

func (t *OffsetTracker) Uncommitted() map[TopicPartition]Position {
	t.mu.Lock()
	defer t.mu.Unlock()

	positions := make(map[TopicPartition]Position)

	for partition, offsets := range t.partitions {
		if position := offsets.position(); position.Offset != offsets.committed {
			positions[partition] = position
		}
	}

	return positions
}

func (t *OffsetTracker) Committed(positions map[TopicPartition]Position) {
	t.mu.Lock()
	defer t.mu.Unlock()

	for partition, position := range positions {
		if offsets, ok := t.partitions[partition]; ok {
			offsets.committed = position.Offset
		}
	}
}

func (t *OffsetTracker) Drain(ctx context.Context, partitions ...TopicPartition) bool {
	for {
		busy, changed := t.busy(partitions)
		if !busy {
			return true
		}

		select {
		case <-ctx.Done():
			return false
		case <-changed:
		}
	}
}

func (t *OffsetTracker) Revoke(partitions ...TopicPartition) {
	t.mu.Lock()
	defer t.mu.Unlock()

	for _, partition := range partitions {
		delete(t.partitions, partition)
	}

	t.notify()
}

func (t *OffsetTracker) find(ticket Ticket) (*partitionOffsets, int) {
	offsets, ok := t.partitions[ticket.Partition]
	if !ok || offsets.generation != ticket.generation {
		return nil, -1
	}

	return offsets, offsets.index(ticket.Offset)
}

func (t *OffsetTracker) busy(partitions []TopicPartition) (bool, <-chan struct{}) {
	t.mu.Lock()
	defer t.mu.Unlock()

	for _, partition := range partitions {
		if offsets, ok := t.partitions[partition]; ok && len(offsets.pending) > 0 {
			return true, t.changed
		}
	}

	return false, t.changed
}

func (t *OffsetTracker) notify() {
	close(t.changed)
	t.changed = make(chan struct{})
}
