package kafka_test

import (
	"bytes"
	"strconv"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
)

func TestRetryWritesAttemptAndReleaseTime(t *testing.T) {
	requireBroker(t)

	const delay = time.Second

	cfg := testConfig(t, 1)
	subscriber, publisher := newPair(t, cfg)
	deliveries := startStream(t, subscriber)
	body := []byte(`{"n":1}`)

	publish(t, publisher, broker.Message{Key: "sku-1", Body: body, Headers: map[string]string{"traceparent": "trace-1"}})

	first := deliveries.next(t)
	requested := time.Now()

	if err := first.Retry(t.Context(), delay); err != nil {
		t.Fatalf("Retry() error = %v, want nil", err)
	}

	scheduled := readRecords(t, cfg.RetryTopic, 1)[0]
	headers := headerValues(scheduled)

	releaseAt, err := time.Parse(time.RFC3339Nano, headers["x-not-before"])
	if err != nil {
		t.Fatalf("x-not-before = %q, want an RFC 3339 time: %v", headers["x-not-before"], err)
	}

	if earliest := requested.Add(delay); releaseAt.Before(earliest) {
		t.Errorf("x-not-before = %v, want at least %v", releaseAt, earliest)
	}

	want := map[string]string{
		"traceparent":          "trace-1",
		"x-attempt":            "2",
		"x-not-before":         headers["x-not-before"],
		"x-original-topic":     cfg.Topic,
		"x-original-partition": "0",
		"x-original-offset":    "0",
	}

	if diff := cmp.Diff(want, headers); diff != "" {
		t.Errorf("retry record headers mismatch (-want +got):\n%s", diff)
	}

	if got := string(scheduled.Key); got != "sku-1" {
		t.Errorf("retry record key = %q, want %q", got, "sku-1")
	}

	second := deliveries.next(t)
	arrived := time.Now()

	if arrived.Before(releaseAt) {
		t.Errorf("redelivery arrived %v before x-not-before", releaseAt.Sub(arrived))
	}

	if got := second.Message().Attempt; got != 2 {
		t.Errorf("redelivery Attempt = %d, want 2", got)
	}

	if got := second.Message().Body; !bytes.Equal(got, body) {
		t.Errorf("redelivery body = %s, want %s", got, body)
	}

	ack(t, second)
}

func TestRetryRecordIsHeldUntilNotBeforeWithoutBlockingTheMainTopic(t *testing.T) {
	requireBroker(t)

	cfg := testConfig(t, 1)
	subscriber, publisher := newPair(t, cfg)
	deliveries := startStream(t, subscriber)

	publish(t, publisher, broker.Message{Body: []byte(`{"n":"warm-up"}`)})
	ack(t, deliveries.next(t))

	held := []byte(`{"n":"held"}`)
	releaseAt := time.Now().Add(3 * time.Second).UTC()

	produceRaw(t, &kgo.Record{
		Topic: cfg.RetryTopic,
		Value: held,
		Headers: []kgo.RecordHeader{
			{Key: "x-attempt", Value: []byte(strconv.Itoa(3))},
			{Key: "x-not-before", Value: []byte(releaseAt.Format(time.RFC3339Nano))},
		},
	})

	live := []byte(`{"n":"live"}`)

	publish(t, publisher, broker.Message{Body: live})

	first := deliveries.next(t)
	if got := first.Message().Body; !bytes.Equal(got, live) {
		t.Errorf("delivery while the retry record is held has body %s, want %s", got, live)
	}

	ack(t, first)

	second := deliveries.next(t)
	arrived := time.Now()

	if arrived.Before(releaseAt) {
		t.Errorf("held record arrived %v before x-not-before", releaseAt.Sub(arrived))
	}

	if got := second.Message().Body; !bytes.Equal(got, held) {
		t.Errorf("held delivery body = %s, want %s", got, held)
	}

	if got := second.Message().Attempt; got != 3 {
		t.Errorf("held delivery Attempt = %d, want 3", got)
	}

	ack(t, second)
}

func TestRetryHoldIsCappedAtTheMaxRetryDelay(t *testing.T) {
	requireBroker(t)

	cfg := testConfig(t, 1)
	cfg.MaxRetryDelay = time.Second

	deliveries := startStream(t, newSubscriber(t, cfg))
	started := time.Now()

	produceRaw(t, &kgo.Record{
		Topic: cfg.RetryTopic,
		Value: []byte(`{"n":"far future"}`),
		Headers: []kgo.RecordHeader{
			{Key: "x-attempt", Value: []byte(strconv.Itoa(2))},
			{Key: "x-not-before", Value: []byte("9999-01-01T00:00:00Z")},
		},
	})

	released := deliveries.next(t)

	if waited := time.Since(started); waited < cfg.MaxRetryDelay {
		t.Errorf("record with a far x-not-before arrived after %v, want at least %v", waited, cfg.MaxRetryDelay)
	}

	if got := released.Message().Attempt; got != 2 {
		t.Errorf("released delivery Attempt = %d, want 2", got)
	}

	ack(t, released)
}

func TestMainTopicHeadersCannotForgeAttemptOrOrigin(t *testing.T) {
	requireBroker(t)

	cfg := testConfig(t, 1)
	subscriber, publisher := newPair(t, cfg)
	deliveries := startStream(t, subscriber)

	publish(t, publisher, broker.Message{
		Body: []byte(`{"n":1}`),
		Headers: map[string]string{
			"x-attempt":            "99",
			"x-original-topic":     "forged",
			"x-original-partition": "7",
			"x-original-offset":    "42",
		},
	})

	received := deliveries.next(t)

	if got := received.Message().Attempt; got != 1 {
		t.Errorf("Attempt of a main topic record with a forged x-attempt = %d, want 1", got)
	}

	if err := received.DeadLetter(t.Context(), "forged"); err != nil {
		t.Fatalf("DeadLetter() error = %v, want nil", err)
	}

	got := headerValues(readRecords(t, cfg.DeadLetterTopic, 1)[0])
	want := map[string]string{
		"x-attempt":            "99",
		"x-dead-letter-reason": "forged",
		"x-original-topic":     cfg.Topic,
		"x-original-partition": "0",
		"x-original-offset":    "0",
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("dead-letter headers mismatch (-want +got):\n%s", diff)
	}
}
