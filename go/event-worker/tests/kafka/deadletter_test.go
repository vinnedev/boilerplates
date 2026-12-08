package kafka_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/google/go-cmp/cmp"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
	"github.com/vinnedev/boilerplates/go/event-worker/services/broker/kafka"
)

func TestDeadLetterRecordCarriesReasonAndOrigin(t *testing.T) {
	requireBroker(t)

	cfg := testConfig(t, 1)
	subscriber, publisher := newPair(t, cfg)
	deliveries := startStream(t, subscriber)

	publish(t, publisher, broker.Message{
		Key:     "sku-1",
		Body:    []byte(`{"n":1}`),
		Headers: map[string]string{"traceparent": "trace-1"},
	})

	received := deliveries.next(t)

	if err := received.DeadLetter(t.Context(), "invalid item: id is required"); err != nil {
		t.Fatalf("DeadLetter() error = %v, want nil", err)
	}

	dead := readRecords(t, cfg.DeadLetterTopic, 1)[0]

	want := map[string]string{
		"traceparent":          "trace-1",
		"x-dead-letter-reason": "invalid item: id is required",
		"x-original-topic":     cfg.Topic,
		"x-original-partition": "0",
		"x-original-offset":    "0",
	}

	if diff := cmp.Diff(want, headerValues(dead)); diff != "" {
		t.Errorf("dead-letter headers mismatch (-want +got):\n%s", diff)
	}

	if got, want := string(dead.Value), `{"n":1}`; got != want {
		t.Errorf("dead-letter body = %s, want %s", got, want)
	}

	if got := string(dead.Key); got != "sku-1" {
		t.Errorf("dead-letter key = %q, want %q", got, "sku-1")
	}
}

func TestDeadLetterAfterRetryKeepsTheFirstOrigin(t *testing.T) {
	requireBroker(t)

	cfg := testConfig(t, 1)
	subscriber, publisher := newPair(t, cfg)
	deliveries := startStream(t, subscriber)

	publish(t, publisher, broker.Message{Body: []byte(`{"n":"skipped"}`)})
	ack(t, deliveries.next(t))

	publish(t, publisher, broker.Message{Body: []byte(`{"n":1}`)})

	if err := deliveries.next(t).Retry(t.Context(), 0); err != nil {
		t.Fatalf("Retry() error = %v, want nil", err)
	}

	retried := deliveries.next(t)

	if err := retried.DeadLetter(t.Context(), "retries exhausted: timeout"); err != nil {
		t.Fatalf("DeadLetter() error = %v, want nil", err)
	}

	headers := headerValues(readRecords(t, cfg.DeadLetterTopic, 1)[0])
	delete(headers, "x-not-before")

	want := map[string]string{
		"x-attempt":            "2",
		"x-dead-letter-reason": "retries exhausted: timeout",
		"x-original-topic":     cfg.Topic,
		"x-original-partition": "0",
		"x-original-offset":    "1",
	}

	if diff := cmp.Diff(want, headers); diff != "" {
		t.Errorf("dead-letter headers after a retry mismatch (-want +got):\n%s", diff)
	}
}

func TestDeadLetterReasonIsTreatedAsUntrustedText(t *testing.T) {
	requireBroker(t)

	tests := []struct {
		name   string
		reason string
		want   string
	}{
		{name: "control_characters", reason: "line one\r\nline two\x00\tend", want: "line one  line two  end"},
		{name: "invalid_utf8", reason: "bad \xff byte", want: "bad � byte"},
		{name: "invisible_and_bidirectional", reason: "safe\u202egnp.exe\u200b\u2028end", want: "safe gnp.exe  end"},
		{name: "oversized", reason: strings.Repeat("é", 4000), want: strings.Repeat("é", 512)},
	}

	cfg := testConfig(t, 1)
	subscriber, publisher := newPair(t, cfg)
	deliveries := startStream(t, subscriber)

	for _, tt := range tests {
		publish(t, publisher, broker.Message{Body: []byte(tt.name)})

		if err := deliveries.next(t).DeadLetter(t.Context(), tt.reason); err != nil {
			t.Fatalf("DeadLetter(%s) error = %v, want nil", tt.name, err)
		}
	}

	dead := readRecords(t, cfg.DeadLetterTopic, len(tests))

	for index, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := headerValues(dead[index])["x-dead-letter-reason"]

			if got != tt.want {
				t.Errorf("x-dead-letter-reason = %q, want %q", got, tt.want)
			}

			if !utf8.ValidString(got) {
				t.Errorf("x-dead-letter-reason = %q, want valid UTF-8", got)
			}
		})
	}
}

func TestUnconfirmedDeadLetterIsRedelivered(t *testing.T) {
	requireBroker(t)

	cfg := testConfig(t, 1)
	cfg.DeadLetterTopic = cfg.Topic + ".missing"

	subscriber, publisher := newPair(t, cfg)
	deliveries := startStream(t, subscriber)

	publish(t, publisher, broker.Message{Body: []byte(`{"n":1}`)})

	first := deliveries.next(t)

	settleCtx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	if err := first.DeadLetter(settleCtx, "contract"); err == nil {
		t.Fatal("DeadLetter() to a missing topic = nil, want an error")
	}

	if err := first.Ack(t.Context()); !errors.Is(err, kafka.ErrSettled) {
		t.Errorf("Ack() after DeadLetter() error = %v, want %v", err, kafka.ErrSettled)
	}

	second := deliveries.next(t)

	if diff := cmp.Diff(first.Message(), second.Message()); diff != "" {
		t.Errorf("redelivered message mismatch (-first +second):\n%s", diff)
	}

	ack(t, second)
	deliveries.expectSilence(t)
}
