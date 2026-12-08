package broker

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"time"
)

type Envelope struct {
	ID         string          `json:"id"`
	Type       string          `json:"type"`
	OccurredAt time.Time       `json:"occurred_at"`
	Data       json.RawMessage `json:"data"`
}

type Route func(ctx context.Context, envelope Envelope) error

type Router struct {
	routes map[string]Route
}

func NewRouter(routes map[string]Route) *Router {
	return &Router{routes: routes}
}

func (r *Router) Handle(ctx context.Context, message Message) error {
	var envelope Envelope

	if err := json.Unmarshal(message.Body, &envelope); err != nil {
		return fmt.Errorf("%w: %w", ErrMalformedEnvelope, err)
	}

	route, ok := r.routes[envelope.Type]
	if !ok {
		return fmt.Errorf("%w: %.64q", ErrUnknownType, envelope.Type)
	}

	return route(ctx, envelope)
}

func JSONRoute[T any](handle func(ctx context.Context, payload T) error) Route {
	return EnvelopeRoute(func(ctx context.Context, _ Envelope, payload T) error {
		return handle(ctx, payload)
	})
}

func EnvelopeRoute[T any](handle func(ctx context.Context, envelope Envelope, payload T) error) Route {
	return func(ctx context.Context, envelope Envelope) error {
		var payload T

		if err := json.Unmarshal(envelope.Data, &payload); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidPayload, err)
		}

		return handle(ctx, envelope, payload)
	}
}

func Encode(messageType string, data any) ([]byte, error) {
	payload, err := json.Marshal(data)
	if err != nil {
		return nil, fmt.Errorf("encode %s payload: %w", messageType, err)
	}

	envelope := Envelope{
		ID:         newID(),
		Type:       messageType,
		OccurredAt: time.Now().UTC(),
		Data:       payload,
	}

	body, err := json.Marshal(envelope)
	if err != nil {
		return nil, fmt.Errorf("encode %s envelope: %w", messageType, err)
	}

	return body, nil
}

func newID() string {
	var raw [16]byte

	_, _ = rand.Read(raw[:])

	raw[6] = raw[6]&0x0f | 0x40
	raw[8] = raw[8]&0x3f | 0x80

	return fmt.Sprintf("%x-%x-%x-%x-%x", raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:16])
}
