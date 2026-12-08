package broker_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
)

type samplePayload struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

func TestRouterHandle(t *testing.T) {
	errDomain := errors.New("domain failure")

	tests := []struct {
		name        string
		body        string
		wantPayload samplePayload
		wantErr     error
	}{
		{
			name:        "routes_by_type",
			body:        `{"id":"e-1","type":"sample.created","data":{"name":"mug","count":2}}`,
			wantPayload: samplePayload{Name: "mug", Count: 2},
		},
		{
			name:        "ignores_unknown_fields",
			body:        `{"type":"sample.created","extra":true,"data":{"name":"mug","count":2,"later":"field"}}`,
			wantPayload: samplePayload{Name: "mug", Count: 2},
		},
		{
			name:    "malformed_envelope",
			body:    `{"type":`,
			wantErr: broker.ErrMalformedEnvelope,
		},
		{
			name:    "malformed_occurred_at",
			body:    `{"type":"sample.created","occurred_at":"yesterday","data":{}}`,
			wantErr: broker.ErrMalformedEnvelope,
		},
		{
			name:    "unknown_type",
			body:    `{"type":"sample.deleted","data":{}}`,
			wantErr: broker.ErrUnknownType,
		},
		{
			name:    "missing_type",
			body:    `{"data":{}}`,
			wantErr: broker.ErrUnknownType,
		},
		{
			name:    "invalid_payload",
			body:    `{"type":"sample.created","data":{"count":"two"}}`,
			wantErr: broker.ErrInvalidPayload,
		},
		{
			name:    "handler_error_is_returned",
			body:    `{"type":"sample.failed","data":{}}`,
			wantErr: errDomain,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got samplePayload

			router := broker.NewRouter(map[string]broker.Route{
				"sample.created": broker.JSONRoute(func(_ context.Context, payload samplePayload) error {
					got = payload

					return nil
				}),
				"sample.failed": broker.JSONRoute(func(context.Context, samplePayload) error {
					return errDomain
				}),
			})

			err := router.Handle(t.Context(), broker.Message{Body: []byte(tt.body)})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Handle() error = %v, want %v", err, tt.wantErr)
			}

			if diff := cmp.Diff(tt.wantPayload, got); diff != "" {
				t.Errorf("Handle() payload mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestRouterErrorsArePermanent(t *testing.T) {
	for _, sentinel := range []error{broker.ErrMalformedEnvelope, broker.ErrUnknownType, broker.ErrInvalidPayload} {
		if !errors.Is(sentinel, broker.ErrPermanent) {
			t.Errorf("errors.Is(%v, ErrPermanent) = false, want true", sentinel)
		}
	}
}

func TestEnvelopeRouteReceivesEnvelope(t *testing.T) {
	var gotID string

	router := broker.NewRouter(map[string]broker.Route{
		"sample.created": broker.EnvelopeRoute(func(_ context.Context, envelope broker.Envelope, _ samplePayload) error {
			gotID = envelope.ID

			return nil
		}),
	})

	body := []byte(`{"id":"0b6c7d0e-8f8e-4f0a-9d1e-6f8f3b8d2a11","type":"sample.created","data":{}}`)

	if err := router.Handle(t.Context(), broker.Message{Body: body}); err != nil {
		t.Fatalf("Handle() error = %v, want nil", err)
	}

	if want := "0b6c7d0e-8f8e-4f0a-9d1e-6f8f3b8d2a11"; gotID != want {
		t.Errorf("EnvelopeRoute() envelope.ID = %q, want %q", gotID, want)
	}
}

func TestEncode(t *testing.T) {
	body, err := broker.Encode("sample.created", samplePayload{Name: "mug", Count: 2})
	if err != nil {
		t.Fatalf("Encode() error = %v, want nil", err)
	}

	var envelope broker.Envelope

	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("Encode() produced invalid JSON: %v", err)
	}

	if envelope.Type != "sample.created" {
		t.Errorf("Encode() type = %q, want %q", envelope.Type, "sample.created")
	}

	if len(envelope.ID) != 36 || envelope.OccurredAt.IsZero() {
		t.Errorf("Encode() id = %q, occurred_at = %v, want a UUID and a time", envelope.ID, envelope.OccurredAt)
	}

	if got, want := string(envelope.Data), `{"name":"mug","count":2}`; got != want {
		t.Errorf("Encode() data = %s, want %s", got, want)
	}

	if _, err := broker.Encode("sample.created", make(chan int)); err == nil {
		t.Error("Encode() with an unsupported value = nil, want an error")
	}
}
