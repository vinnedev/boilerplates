package kafka

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
)

var (
	ErrClosed     = errors.New("kafka subscriber closed")
	ErrSubscribed = errors.New("kafka subscriber already has an active subscription")
)

type redelivery struct {
	record *kgo.Record
	ticket Ticket
	due    time.Time
}

type retryHold struct {
	offset    int64
	releaseAt time.Time
	paused    bool
}

type Subscriber struct {
	config   Config
	logger   *slog.Logger
	producer *kgo.Client
	tracker  *OffsetTracker
	slots    chan struct{}
	blocked  chan struct{}
	unlocked chan struct{}
	held     map[TopicPartition]retryHold
	active   sync.Mutex
	commits  sync.Mutex
	closing  atomic.Bool

	mu           sync.Mutex
	consumer     *kgo.Client
	closed       bool
	redeliveries []redelivery
	keys         map[string]struct{}
}

func NewSubscriber(cfg Config, logger *slog.Logger) (*Subscriber, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	if logger == nil {
		return nil, fmt.Errorf("%w: logger is required", ErrInvalidConfig)
	}

	producer, err := newProducer(cfg, logger)
	if err != nil {
		return nil, err
	}

	return &Subscriber{
		config:   cfg,
		logger:   logger,
		producer: producer,
		tracker:  NewOffsetTracker(),
		slots:    make(chan struct{}, cfg.MaxInFlight),
		blocked:  make(chan struct{}, 1),
		unlocked: make(chan struct{}, 1),
		held:     make(map[TopicPartition]retryHold),
		keys:     make(map[string]struct{}),
	}, nil
}

func (s *Subscriber) Subscribe(ctx context.Context, deliveries chan<- broker.Delivery) error {
	if !s.active.TryLock() {
		return ErrSubscribed
	}

	defer s.active.Unlock()

	consumer, err := s.join()
	if err != nil {
		return err
	}

	s.logger.Info("kafka subscription started",
		slog.String("topic", s.config.Topic),
		slog.String("retry_topic", s.config.RetryTopic),
		slog.String("group", s.config.GroupID),
	)

	commitCtx, stopCommits := context.WithCancel(ctx)

	var committer sync.WaitGroup

	committer.Go(func() { s.commitEvery(commitCtx, consumer) })

	err = s.fetch(ctx, consumer, deliveries)

	stopCommits()
	committer.Wait()

	if commitErr := s.commit(context.WithoutCancel(ctx), consumer); commitErr != nil {
		s.logger.Warn("kafka commit on shutdown failed", slog.String("error", commitErr.Error()))
	}

	return err
}

func (s *Subscriber) Ping(ctx context.Context) error {
	if err := s.producer.Ping(ctx); err != nil {
		return fmt.Errorf("ping kafka: %w", err)
	}

	return nil
}

func (s *Subscriber) Close() error {
	s.mu.Lock()
	consumer, closed := s.consumer, s.closed
	s.closed = true
	s.mu.Unlock()

	if closed {
		return nil
	}

	defer s.producer.Close()

	if consumer == nil {
		return nil
	}

	s.closing.Store(true)

	err := s.commit(context.Background(), consumer)

	consumer.CloseAllowingRebalance()

	return err
}

func (s *Subscriber) join() (*kgo.Client, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return nil, ErrClosed
	}

	if s.consumer != nil {
		return s.consumer, nil
	}

	consumer, err := newConsumer(s.config, s.logger, groupHooks{
		assigned: s.assigned,
		revoked:  s.revoked,
		lost:     s.lost,
		blocked:  s.rebalanceBlocked,
	})
	if err != nil {
		return nil, err
	}

	s.consumer = consumer

	return consumer, nil
}

func (s *Subscriber) fetch(ctx context.Context, consumer *kgo.Client, deliveries chan<- broker.Delivery) error {
	for ctx.Err() == nil {
		now := time.Now()

		s.resume(consumer, now)

		if pending, ok := s.due(now); ok {
			s.redeliver(ctx, deliveries, pending)

			continue
		}

		if !s.reserve(ctx, now) {
			continue
		}

		handed, err := s.next(ctx, consumer, deliveries)
		if !handed {
			s.release("")
		}

		if errors.Is(err, kgo.ErrClientClosed) {
			return s.stopped(ctx)
		}

		if err != nil {
			s.backoff(ctx)
		}
	}

	return nil
}

func (s *Subscriber) next(ctx context.Context, consumer *kgo.Client, deliveries chan<- broker.Delivery) (bool, error) {
	select {
	case <-s.blocked:
	default:
	}

	pollCtx, cancel := context.WithDeadline(ctx, s.wakeAt(time.Now()))
	fetches := consumer.PollRecords(pollCtx, 1)

	cancel()

	defer consumer.AllowRebalance()

	err := s.fetchError(fetches)

	records := fetches.Records()
	if len(records) == 0 {
		return false, err
	}

	return s.dispatch(ctx, consumer, deliveries, records[0]), nil
}

func (s *Subscriber) dispatch(ctx context.Context, consumer *kgo.Client, deliveries chan<- broker.Delivery, record *kgo.Record) bool {
	partition := TopicPartition{Topic: record.Topic, Partition: record.Partition}

	if s.holdBack(consumer, partition, record) {
		return false
	}

	key := string(record.Key)

	if !s.acquire(ctx, key) {
		rewind(consumer, record)

		return false
	}

	ticket := s.tracker.Track(partition, record.Offset, record.LeaderEpoch)

	select {
	case deliveries <- newDelivery(s, record, ticket):
		delete(s.held, partition)

		return true
	case <-ctx.Done():
	case <-s.blocked:
	}

	s.tracker.Forget(ticket)
	s.unlock(key)
	rewind(consumer, record)

	return false
}

func (s *Subscriber) holdBack(consumer *kgo.Client, partition TopicPartition, record *kgo.Record) bool {
	if record.Topic != s.config.RetryTopic {
		return false
	}

	now := time.Now()

	current, known := s.held[partition]
	if !known || current.offset != record.Offset {
		current = retryHold{offset: record.Offset, releaseAt: earliest(notBefore(record), now.Add(s.config.MaxRetryDelay))}
	}

	if !current.releaseAt.After(now) {
		return false
	}

	consumer.PauseFetchPartitions(map[string][]int32{record.Topic: {record.Partition}})
	rewind(consumer, record)

	current.paused = true
	s.held[partition] = current

	return true
}

func (s *Subscriber) acquire(ctx context.Context, key string) bool {
	if key == "" {
		return true
	}

	timer := time.NewTimer(time.Until(s.wakeAt(time.Now())))
	defer timer.Stop()

	for !s.lock(key) {
		select {
		case <-s.unlocked:
		case <-ctx.Done():
			return false
		case <-s.blocked:
			return false
		case <-timer.C:
			return false
		}
	}

	return true
}

func (s *Subscriber) lock(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, inFlight := s.keys[key]; inFlight {
		return false
	}

	s.keys[key] = struct{}{}

	return true
}

func (s *Subscriber) unlock(key string) {
	if key == "" {
		return
	}

	s.mu.Lock()
	delete(s.keys, key)
	s.mu.Unlock()

	select {
	case s.unlocked <- struct{}{}:
	default:
	}
}

func (s *Subscriber) reserve(ctx context.Context, now time.Time) bool {
	timer := time.NewTimer(s.wakeAt(now).Sub(now))
	defer timer.Stop()

	select {
	case s.slots <- struct{}{}:
		return true
	case <-ctx.Done():
		return false
	case <-timer.C:
		return false
	}
}

func (s *Subscriber) redeliver(ctx context.Context, deliveries chan<- broker.Delivery, pending redelivery) {
	select {
	case deliveries <- newDelivery(s, pending.record, pending.ticket):
		s.dequeue()
	case <-ctx.Done():
	}
}

func (s *Subscriber) resume(consumer *kgo.Client, now time.Time) {
	released := make(map[string][]int32)

	for partition, current := range s.held {
		if !current.paused || current.releaseAt.After(now) {
			continue
		}

		released[partition.Topic] = append(released[partition.Topic], partition.Partition)
		current.paused = false
		s.held[partition] = current
	}

	if len(released) > 0 {
		consumer.ResumeFetchPartitions(released)
	}
}

func (s *Subscriber) wakeAt(now time.Time) time.Time {
	wake := now.Add(s.config.ReconnectDelay)

	for _, current := range s.held {
		if current.paused {
			wake = earliest(wake, current.releaseAt)
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if len(s.redeliveries) > 0 && s.redeliveries[0].due.Before(wake) {
		wake = s.redeliveries[0].due
	}

	return wake
}

func (s *Subscriber) due(now time.Time) (redelivery, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for len(s.redeliveries) > 0 && !s.tracker.Owns(s.redeliveries[0].ticket) {
		delete(s.keys, string(s.redeliveries[0].record.Key))

		s.redeliveries = s.redeliveries[1:]

		<-s.slots
	}

	if len(s.redeliveries) == 0 || s.redeliveries[0].due.After(now) {
		return redelivery{}, false
	}

	return s.redeliveries[0], true
}

func (s *Subscriber) dequeue() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.redeliveries = s.redeliveries[1:]
}

func (s *Subscriber) requeue(record *kgo.Record, ticket Ticket) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.redeliveries = append(s.redeliveries, redelivery{
		record: record,
		ticket: ticket,
		due:    time.Now().Add(s.config.ReconnectDelay),
	})
}

func (s *Subscriber) release(key string) {
	<-s.slots

	s.unlock(key)
}

func (s *Subscriber) fetchError(fetches kgo.Fetches) error {
	var failure error

	fetches.EachError(func(topic string, partition int32, err error) {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return
		}

		failure = err

		if errors.Is(err, kgo.ErrClientClosed) {
			return
		}

		s.logger.Warn("kafka fetch failed",
			slog.String("topic", topic),
			slog.Int("partition", int(partition)),
			slog.String("error", err.Error()),
			slog.String("retry_in", s.config.ReconnectDelay.String()),
		)
	})

	return failure
}

func (s *Subscriber) stopped(ctx context.Context) error {
	if ctx.Err() != nil {
		return nil
	}

	return ErrClosed
}

func (s *Subscriber) backoff(ctx context.Context) {
	timer := time.NewTimer(s.config.ReconnectDelay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}

func (s *Subscriber) commitEvery(ctx context.Context, consumer *kgo.Client) {
	ticker := time.NewTicker(s.config.CommitInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}

		if err := s.commit(ctx, consumer); err != nil && ctx.Err() == nil {
			s.logger.Warn("kafka commit failed", slog.String("error", err.Error()))
		}
	}
}

func (s *Subscriber) commit(ctx context.Context, consumer *kgo.Client) error {
	s.commits.Lock()
	defer s.commits.Unlock()

	positions := s.tracker.Uncommitted()
	if len(positions) == 0 {
		return nil
	}

	commitCtx, cancel := context.WithTimeout(ctx, s.config.SettleTimeout)
	defer cancel()

	var failure error

	consumer.CommitOffsetsSync(commitCtx, commitOffsets(positions),
		func(_ *kgo.Client, _ *kmsg.OffsetCommitRequest, response *kmsg.OffsetCommitResponse, err error) {
			failure = commitError(response, err)
		},
	)

	if failure != nil {
		return fmt.Errorf("commit offsets: %w", failure)
	}

	s.tracker.Committed(positions)

	return nil
}

func (s *Subscriber) assigned(_ context.Context, _ *kgo.Client, assignment map[string][]int32) {
	if len(assignment) == 0 {
		return
	}

	s.logger.Info("kafka partitions assigned", slog.Any("partitions", assignment))
}

func (s *Subscriber) revoked(ctx context.Context, consumer *kgo.Client, assignment map[string][]int32) {
	partitions := flatten(assignment)
	if len(partitions) == 0 {
		return
	}

	if !s.closing.Load() {
		s.drain(ctx, partitions)
	}

	if err := s.commit(ctx, consumer); err != nil {
		s.logger.Warn("kafka commit on revoke failed", slog.String("error", err.Error()))
	}

	s.tracker.Revoke(partitions...)

	s.logger.Info("kafka partitions revoked", slog.Any("partitions", assignment))
}

func (s *Subscriber) lost(_ context.Context, _ *kgo.Client, assignment map[string][]int32) {
	partitions := flatten(assignment)
	if len(partitions) == 0 {
		return
	}

	s.tracker.Revoke(partitions...)

	s.logger.Warn("kafka partitions lost", slog.Any("partitions", assignment))
}

func (s *Subscriber) rebalanceBlocked(context.Context, *kgo.Client) {
	select {
	case s.blocked <- struct{}{}:
	default:
	}
}

func (s *Subscriber) drain(ctx context.Context, partitions []TopicPartition) {
	drainCtx, cancel := context.WithTimeout(ctx, s.config.SettleTimeout)
	defer cancel()

	if !s.tracker.Drain(drainCtx, partitions...) {
		s.logger.Warn("kafka revoke left deliveries in flight", slog.String("waited", s.config.SettleTimeout.String()))
	}
}

func earliest(first, second time.Time) time.Time {
	if first.Before(second) {
		return first
	}

	return second
}

func rewind(consumer *kgo.Client, record *kgo.Record) {
	consumer.SetOffsets(map[string]map[int32]kgo.EpochOffset{
		record.Topic: {record.Partition: {Epoch: record.LeaderEpoch, Offset: record.Offset}},
	})
}

func flatten(assignment map[string][]int32) []TopicPartition {
	var partitions []TopicPartition

	for topic, numbers := range assignment {
		for _, number := range numbers {
			partitions = append(partitions, TopicPartition{Topic: topic, Partition: number})
		}
	}

	return partitions
}

func commitOffsets(positions map[TopicPartition]Position) map[string]map[int32]kgo.EpochOffset {
	offsets := make(map[string]map[int32]kgo.EpochOffset)

	for partition, position := range positions {
		if offsets[partition.Topic] == nil {
			offsets[partition.Topic] = make(map[int32]kgo.EpochOffset)
		}

		offsets[partition.Topic][partition.Partition] = kgo.EpochOffset{
			Epoch:  position.LeaderEpoch,
			Offset: position.Offset,
		}
	}

	return offsets
}

func commitError(response *kmsg.OffsetCommitResponse, err error) error {
	if err != nil {
		return err
	}

	for _, topic := range response.Topics {
		for _, partition := range topic.Partitions {
			if partitionErr := kerr.ErrorForCode(partition.ErrorCode); partitionErr != nil {
				return partitionErr
			}
		}
	}

	return nil
}
