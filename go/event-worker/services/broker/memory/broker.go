package memory

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
)

var ErrClosed = errors.New("memory broker closed")

type DeadLetter struct {
	Message broker.Message
	Reason  string
}

type Broker struct {
	queue       chan broker.Message
	done        chan struct{}
	closeOnce   sync.Once
	sequence    atomic.Int64
	mu          sync.Mutex
	acked       []broker.Message
	deadLetters []DeadLetter
}

func New(capacity int) *Broker {
	return &Broker{
		queue: make(chan broker.Message, capacity),
		done:  make(chan struct{}),
	}
}

func (b *Broker) Publish(ctx context.Context, message broker.Message) error {
	if message.ID == "" {
		message.ID = strconv.FormatInt(b.sequence.Add(1), 10)
	}

	if message.Timestamp.IsZero() {
		message.Timestamp = time.Now().UTC()
	}

	message.Attempt = max(message.Attempt, 1)
	message.Headers = maps.Clone(message.Headers)
	message.Body = slices.Clone(message.Body)

	select {
	case b.queue <- message:
		return nil
	case <-b.done:
		return ErrClosed
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (b *Broker) Subscribe(ctx context.Context, deliveries chan<- broker.Delivery) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-b.done:
			return ErrClosed
		case message := <-b.queue:
			select {
			case deliveries <- &delivery{broker: b, message: message}:
			case <-ctx.Done():
				b.restore(message)

				return nil
			}
		}
	}
}

func (b *Broker) Ping(context.Context) error {
	select {
	case <-b.done:
		return ErrClosed
	default:
		return nil
	}
}

func (b *Broker) Close() error {
	b.closeOnce.Do(func() { close(b.done) })

	return nil
}

func (b *Broker) Acked() []broker.Message {
	b.mu.Lock()
	defer b.mu.Unlock()

	return slices.Clone(b.acked)
}

func (b *Broker) DeadLetters() []DeadLetter {
	b.mu.Lock()
	defer b.mu.Unlock()

	return slices.Clone(b.deadLetters)
}

func (b *Broker) requeue(message broker.Message) {
	select {
	case b.queue <- message:
	case <-b.done:
	}
}

func (b *Broker) restore(message broker.Message) {
	select {
	case b.queue <- message:
	default:
		go b.requeue(message)
	}
}

type delivery struct {
	broker  *Broker
	message broker.Message
}

func (d *delivery) Message() broker.Message {
	return d.message
}

func (d *delivery) Ack(context.Context) error {
	d.broker.mu.Lock()
	defer d.broker.mu.Unlock()

	d.broker.acked = append(d.broker.acked, d.message)

	return nil
}

func (d *delivery) Retry(_ context.Context, delay time.Duration) error {
	next := d.message
	next.Attempt++

	time.AfterFunc(delay, func() { d.broker.requeue(next) })

	return nil
}

func (d *delivery) DeadLetter(_ context.Context, reason string) error {
	d.broker.mu.Lock()
	defer d.broker.mu.Unlock()

	d.broker.deadLetters = append(d.broker.deadLetters, DeadLetter{Message: d.message, Reason: reason})

	return nil
}
