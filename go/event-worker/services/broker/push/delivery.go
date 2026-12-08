package push

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
)

var ErrAlreadySettled = errors.New("push delivery already settled")

type decision struct {
	status     int
	retryAfter time.Duration
}

type delivery struct {
	message broker.Message
	settled chan decision
}

func newDelivery(message broker.Message) *delivery {
	return &delivery{message: message, settled: make(chan decision, 1)}
}

func (d *delivery) Message() broker.Message {
	return d.message
}

func (d *delivery) Ack(context.Context) error {
	return d.settle(decision{status: http.StatusAccepted})
}

func (d *delivery) Retry(_ context.Context, delay time.Duration) error {
	return d.settle(decision{status: http.StatusServiceUnavailable, retryAfter: delay})
}

func (d *delivery) DeadLetter(context.Context, string) error {
	return d.settle(decision{status: http.StatusUnprocessableEntity})
}

func (d *delivery) settle(result decision) error {
	select {
	case d.settled <- result:
		return nil
	default:
		return ErrAlreadySettled
	}
}
