package sqs_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awssqs "github.com/aws/aws-sdk-go-v2/service/sqs"
	sqstypes "github.com/aws/aws-sdk-go-v2/service/sqs/types"
	"github.com/google/go-cmp/cmp"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
	"github.com/vinnedev/boilerplates/go/event-worker/services/broker/sqs"
)

func TestDeadLetterQueueReceivesReason(t *testing.T) {
	requireEmulator(t)

	cfg := testConfig(t, false)
	subscriber, publisher := newPair(t, cfg)
	client := adminClient(t)
	stream := subscribe(t, subscriber)

	publish(t, publisher, broker.Message{
		Body:    []byte(`{"n":1}`),
		Headers: map[string]string{"traceparent": "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"},
	})

	received := stream.next(t)

	if err := received.DeadLetter(t.Context(), "invalid item: id is required"); err != nil {
		t.Fatalf("DeadLetter() error = %v, want nil", err)
	}

	dead := receiveOne(t, client, cfg.DeadLetterQueueURL)

	want := map[string]string{
		sqs.AttributeDeadLetterReason:  "invalid item: id is required",
		sqs.AttributeOriginalQueue:     cfg.QueueURL,
		sqs.AttributeOriginalMessageID: received.Message().ID,
		"traceparent":                  "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01",
	}

	if diff := cmp.Diff(want, stringAttributes(dead)); diff != "" {
		t.Errorf("dead letter attributes mismatch (-want +got):\n%s", diff)
	}

	if got, want := aws.ToString(dead.Body), `{"n":1}`; got != want {
		t.Errorf("dead letter body = %s, want %s", got, want)
	}

	awaitDepth(t, client, cfg.QueueURL, 0, 0)
}

func TestDeadLetterKeepsReasonWhenAttributesAreFull(t *testing.T) {
	requireEmulator(t)

	cfg := testConfig(t, false)
	subscriber, publisher := newPair(t, cfg)
	client := adminClient(t)
	stream := subscribe(t, subscriber)
	headers := make(map[string]string, 10)

	for index := range 10 {
		headers[fmt.Sprintf("header-%02d", index)] = "value"
	}

	publish(t, publisher, broker.Message{Body: []byte(`{"n":1}`), Headers: headers})

	if err := stream.next(t).DeadLetter(t.Context(), "full\x00\x01"); err != nil {
		t.Fatalf("DeadLetter() with 10 attributes error = %v, want nil", err)
	}

	attributes := stringAttributes(receiveOne(t, client, cfg.DeadLetterQueueURL))

	if got := len(attributes); got != 10 {
		t.Errorf("dead letter attribute count = %d, want 10", got)
	}

	if got := attributes[sqs.AttributeDeadLetterReason]; got != "full" {
		t.Errorf("dead letter %s = %q, want %q", sqs.AttributeDeadLetterReason, got, "full")
	}

	if got := attributes[sqs.AttributeOriginalQueue]; got != cfg.QueueURL {
		t.Errorf("dead letter %s = %q, want %q", sqs.AttributeOriginalQueue, got, cfg.QueueURL)
	}

	if _, ok := attributes[sqs.AttributeOriginalMessageID]; !ok {
		t.Errorf("dead letter attributes = %v, want %s present", attributes, sqs.AttributeOriginalMessageID)
	}

	for _, kept := range []string{"header-00", "header-06"} {
		if _, ok := attributes[kept]; !ok {
			t.Errorf("dead letter attributes = %v, want %s kept in name order", attributes, kept)
		}
	}

	awaitDepth(t, client, cfg.QueueURL, 0, 0)
}

func TestDeadLetterFailureKeepsOriginal(t *testing.T) {
	requireEmulator(t)

	cfg := testConfig(t, false)
	cfg.DeadLetterQueueURL = strings.TrimSuffix(cfg.DeadLetterQueueURL, "-dlq") + "-missing"

	subscriber, publisher := newPair(t, cfg)
	stream := subscribe(t, subscriber)

	publish(t, publisher, broker.Message{Body: []byte(`{"n":1}`)})

	first := stream.next(t)
	failed := time.Now()

	if err := first.DeadLetter(t.Context(), "contract"); err == nil {
		t.Fatal("DeadLetter() to a missing queue error = nil, want an error")
	}

	again := stream.next(t)

	if elapsed := time.Since(failed); elapsed < cfg.DeadLetterBackoff {
		t.Errorf("redelivery after a failed DeadLetter() arrived after %v, want at least %v", elapsed, cfg.DeadLetterBackoff)
	}

	if got, want := again.Message().ID, first.Message().ID; got != want {
		t.Errorf("redelivered message ID = %q, want %q", got, want)
	}

	if got := again.Message().Attempt; got != 2 {
		t.Errorf("redelivered Attempt = %d, want 2", got)
	}

	if err := again.Ack(t.Context()); err != nil {
		t.Errorf("Ack() error = %v, want nil", err)
	}
}

func TestAttemptComesFromReceiveCount(t *testing.T) {
	requireEmulator(t)

	cfg := testConfig(t, false)
	subscriber, publisher := newPair(t, cfg)
	client := adminClient(t)

	publish(t, publisher, broker.Message{Body: []byte(`{"n":1}`)})

	foreign := receiveOne(t, client, cfg.QueueURL)

	_, err := client.ChangeMessageVisibility(t.Context(), &awssqs.ChangeMessageVisibilityInput{
		QueueUrl:          aws.String(cfg.QueueURL),
		ReceiptHandle:     foreign.ReceiptHandle,
		VisibilityTimeout: 0,
	})
	if err != nil {
		t.Fatalf("ChangeMessageVisibility() error = %v, want nil", err)
	}

	stream := subscribe(t, subscriber)

	second := stream.next(t)
	if got := second.Message().Attempt; got != 2 {
		t.Errorf("Attempt after one foreign receive = %d, want 2", got)
	}

	if err := second.Retry(t.Context(), 0); err != nil {
		t.Fatalf("Retry() error = %v, want nil", err)
	}

	third := stream.next(t)
	if got := third.Message().Attempt; got != 3 {
		t.Errorf("Attempt after Retry() = %d, want 3", got)
	}

	if err := third.Ack(t.Context()); err != nil {
		t.Errorf("Ack() error = %v, want nil", err)
	}
}

func TestRetryClampsDelayToVisibilityMaximum(t *testing.T) {
	requireEmulator(t)

	cfg := testConfig(t, false)
	subscriber, publisher := newPair(t, cfg)
	client := adminClient(t)
	stream := subscribe(t, subscriber)

	publish(t, publisher, broker.Message{Body: []byte(`{"n":1}`)})

	received := stream.next(t)

	if err := received.Retry(t.Context(), 48*time.Hour); err != nil {
		t.Fatalf("Retry(48h) error = %v, want nil", err)
	}

	if err := stream.stop(t); err != nil {
		t.Fatalf("Subscribe() after cancel = %v, want nil", err)
	}

	awaitDepth(t, client, cfg.QueueURL, 0, 1)
}

func TestReleasesHeldMessagesOnCancel(t *testing.T) {
	requireEmulator(t)

	cfg := testConfig(t, false)
	cfg.MaxMessages = 3

	subscriber, publisher := newPair(t, cfg)
	client := adminClient(t)

	for _, body := range []string{`{"n":1}`, `{"n":2}`, `{"n":3}`} {
		publish(t, publisher, broker.Message{Body: []byte(body)})
	}

	awaitDepth(t, client, cfg.QueueURL, 3, 0)

	stream := subscribe(t, subscriber)
	taken := stream.next(t)

	if err := taken.Ack(t.Context()); err != nil {
		t.Fatalf("Ack() error = %v, want nil", err)
	}

	if err := stream.stop(t); err != nil {
		t.Fatalf("Subscribe() after cancel = %v, want nil", err)
	}

	awaitDepth(t, client, cfg.QueueURL, 2, 0)
}

func TestReleasesMessagesHeldPastLimit(t *testing.T) {
	requireEmulator(t)

	cfg := testConfig(t, false)
	cfg.MaxMessages = 2
	cfg.VisibilityTimeout = 4 * time.Second
	cfg.ProcessingTimeout = 2 * time.Second

	subscriber, publisher := newPair(t, cfg)
	client := adminClient(t)

	publish(t, publisher, broker.Message{Body: []byte(`{"n":1}`)})
	publish(t, publisher, broker.Message{Body: []byte(`{"n":2}`)})
	awaitDepth(t, client, cfg.QueueURL, 2, 0)

	stream := subscribe(t, subscriber)
	first := stream.next(t)

	if err := first.Ack(t.Context()); err != nil {
		t.Fatalf("Ack() error = %v, want nil", err)
	}

	holdLimit := time.NewTimer(cfg.VisibilityTimeout - cfg.ProcessingTimeout + 500*time.Millisecond)
	defer holdLimit.Stop()

	<-holdLimit.C

	second := stream.next(t)

	if got := second.Message().Attempt; got != 2 {
		t.Errorf("Attempt of a released message = %d, want 2", got)
	}

	if err := second.Ack(t.Context()); err != nil {
		t.Errorf("Ack() error = %v, want nil", err)
	}
}

func TestSubscribeKeepsPollingThroughReceiveErrors(t *testing.T) {
	requireEmulator(t)

	cfg := testConfig(t, false)
	client := adminClient(t)
	missingName := queueName(t) + "-late"
	cfg.QueueURL = strings.TrimSuffix(cfg.QueueURL, queueNameFromURL(cfg.QueueURL)) + missingName

	subscriber, err := sqs.NewSubscriber(t.Context(), cfg, quietLogger())
	if err != nil {
		t.Fatalf("NewSubscriber() error = %v, want nil", err)
	}

	t.Cleanup(func() { _ = subscriber.Close() })

	stream := subscribe(t, subscriber)

	select {
	case returned := <-stream.finished:
		stream.finished <- returned

		t.Fatalf("Subscribe() on a missing queue returned %v, want it to keep polling", returned)
	case <-time.After(time.Second):
	}

	if got := createQueue(t, client, missingName, nil); got != cfg.QueueURL {
		t.Fatalf("CreateQueue(%q) = %q, want %q", missingName, got, cfg.QueueURL)
	}

	publisher, err := sqs.NewPublisher(t.Context(), cfg)
	if err != nil {
		t.Fatalf("NewPublisher() error = %v, want nil", err)
	}

	t.Cleanup(func() { _ = publisher.Close() })

	publish(t, publisher, broker.Message{Body: []byte(`{"n":1}`)})

	if err := stream.next(t).Ack(t.Context()); err != nil {
		t.Errorf("Ack() error = %v, want nil", err)
	}
}

func TestPingChecksBothQueues(t *testing.T) {
	requireEmulator(t)

	cfg := testConfig(t, false)

	healthy, _ := newPair(t, cfg)
	if err := healthy.Ping(t.Context()); err != nil {
		t.Errorf("Ping() with existing queues error = %v, want nil", err)
	}

	broken := cfg
	broken.DeadLetterQueueURL = cfg.DeadLetterQueueURL + "-missing"

	missing, err := sqs.NewSubscriber(t.Context(), broken, quietLogger())
	if err != nil {
		t.Fatalf("NewSubscriber() error = %v, want nil", err)
	}

	t.Cleanup(func() { _ = missing.Close() })

	if err := missing.Ping(t.Context()); err == nil {
		t.Error("Ping() with a missing dead-letter queue error = nil, want an error")
	}
}

func TestFIFOKeyAndDeadLetterGroup(t *testing.T) {
	requireEmulator(t)

	cfg := testConfig(t, true)
	subscriber, publisher := newPair(t, cfg)
	client := adminClient(t)

	if err := publisher.Publish(t.Context(), broker.Message{Body: []byte(`{"n":0}`)}); !errors.Is(err, sqs.ErrMissingMessageGroup) {
		t.Errorf("Publish() without a key to a FIFO queue error = %v, want %v", err, sqs.ErrMissingMessageGroup)
	}

	stream := subscribe(t, subscriber)

	publish(t, publisher, broker.Message{ID: "message-1", Key: "sku-1", Body: []byte(`{"n":1}`)})

	received := stream.next(t)

	if got := received.Message().Key; got != "sku-1" {
		t.Errorf("FIFO delivery Key = %q, want %q", got, "sku-1")
	}

	if err := received.DeadLetter(t.Context(), "contract"); err != nil {
		t.Fatalf("DeadLetter() error = %v, want nil", err)
	}

	dead := receiveOne(t, client, cfg.DeadLetterQueueURL)
	group := dead.Attributes[string(sqstypes.MessageSystemAttributeNameMessageGroupId)]

	if group != "sku-1" {
		t.Errorf("dead letter MessageGroupId = %q, want %q", group, "sku-1")
	}
}

func TestFIFOHandsOffOneMessagePerGroup(t *testing.T) {
	requireEmulator(t)

	cfg := testConfig(t, true)
	subscriber, publisher := newPair(t, cfg)

	publish(t, publisher, broker.Message{ID: "message-1", Key: "sku-1", Body: []byte(`{"n":1}`)})
	publish(t, publisher, broker.Message{ID: "message-2", Key: "sku-1", Body: []byte(`{"n":2}`)})

	stream := subscribe(t, subscriber)
	first := stream.next(t)

	select {
	case early := <-stream.deliveries:
		t.Fatalf("second message of the group delivered before the first was settled: %s", early.Message().Body)
	case <-time.After(2 * time.Second):
	}

	if err := first.Ack(t.Context()); err != nil {
		t.Fatalf("Ack() error = %v, want nil", err)
	}

	second := stream.next(t)

	if got, want := string(second.Message().Body), `{"n":2}`; got != want {
		t.Errorf("second FIFO delivery body = %s, want %s", got, want)
	}

	if err := second.Ack(t.Context()); err != nil {
		t.Errorf("Ack() error = %v, want nil", err)
	}
}

func TestPublishRejectsInvalidBody(t *testing.T) {
	missing := t.TempDir()

	t.Setenv("AWS_PROFILE", "")
	t.Setenv("AWS_CONFIG_FILE", missing+"/config")
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", missing+"/credentials")

	cfg := validConfig()
	cfg.Endpoint = "http://127.0.0.1:9"

	publisher, err := sqs.NewPublisher(t.Context(), cfg)
	if err != nil {
		t.Fatalf("NewPublisher() error = %v, want nil", err)
	}

	t.Cleanup(func() { _ = publisher.Close() })

	err = publisher.Publish(t.Context(), broker.Message{Body: []byte{0xff, 0xfe}})
	if !errors.Is(err, sqs.ErrInvalidBody) {
		t.Errorf("Publish() with invalid UTF-8 error = %v, want %v", err, sqs.ErrInvalidBody)
	}
}

func receiveOne(t *testing.T, client *awssqs.Client, queueURL string) sqstypes.Message {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), deliveryTimeout)
	defer cancel()

	for ctx.Err() == nil {
		output, err := client.ReceiveMessage(ctx, &awssqs.ReceiveMessageInput{
			QueueUrl:                    aws.String(queueURL),
			MaxNumberOfMessages:         1,
			WaitTimeSeconds:             1,
			MessageAttributeNames:       []string{"All"},
			MessageSystemAttributeNames: []sqstypes.MessageSystemAttributeName{sqstypes.MessageSystemAttributeNameAll},
		})
		if err != nil {
			t.Fatalf("ReceiveMessage(%q) error = %v, want nil", queueURL, err)
		}

		if len(output.Messages) == 1 {
			return output.Messages[0]
		}
	}

	t.Fatalf("no message in %q within %v", queueURL, deliveryTimeout)

	return sqstypes.Message{}
}

func awaitDepth(t *testing.T, client *awssqs.Client, queueURL string, wantVisible, wantHidden int) {
	t.Helper()

	deadline := time.Now().Add(deliveryTimeout)

	for {
		visible, hidden := queueDepth(t, client, queueURL)
		if visible == wantVisible && hidden == wantHidden {
			return
		}

		if time.Now().After(deadline) {
			t.Fatalf("queue depth of %q = (visible %d, hidden %d), want (visible %d, hidden %d)", queueURL, visible, hidden, wantVisible, wantHidden)
		}

		pause := time.NewTimer(100 * time.Millisecond)

		select {
		case <-t.Context().Done():
			pause.Stop()
			t.Fatal("test context done while waiting for queue depth")
		case <-pause.C:
		}
	}
}

func stringAttributes(message sqstypes.Message) map[string]string {
	attributes := make(map[string]string, len(message.MessageAttributes))

	for name, value := range message.MessageAttributes {
		attributes[name] = aws.ToString(value.StringValue)
	}

	return attributes
}

func queueNameFromURL(queueURL string) string {
	return queueURL[strings.LastIndex(queueURL, "/")+1:]
}
