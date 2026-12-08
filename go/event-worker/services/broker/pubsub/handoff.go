package pubsub

import (
	"sync"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
)

type handoff struct {
	deliveries chan<- broker.Delivery
	stopped    chan struct{}
	stopOnce   sync.Once
	mu         sync.RWMutex
	closed     bool
}

func newHandoff(deliveries chan<- broker.Delivery) *handoff {
	return &handoff{deliveries: deliveries, stopped: make(chan struct{})}
}

func (h *handoff) offer(current broker.Delivery) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()

	if h.closed {
		return false
	}

	select {
	case h.deliveries <- current:
		return true
	case <-h.stopped:
		return false
	}
}

func (h *handoff) stop() {
	h.stopOnce.Do(func() { close(h.stopped) })

	h.mu.Lock()
	h.closed = true
	h.mu.Unlock()
}
