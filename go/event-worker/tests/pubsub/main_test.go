package pubsub_test

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	pubsubv2 "cloud.google.com/go/pubsub/v2"
	"cloud.google.com/go/pubsub/v2/apiv1/pubsubpb"
	"github.com/testcontainers/testcontainers-go"
	gcloudpubsub "github.com/testcontainers/testcontainers-go/modules/gcloud/pubsub"
	"google.golang.org/protobuf/types/known/durationpb"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
	"github.com/vinnedev/boilerplates/go/event-worker/services/broker/pubsub"
)

const (
	defaultImage        = "gcr.io/google.com/cloudsdktool/google-cloud-cli:594.0.1-emulators@sha256:17b4e7f940db19984c051a321c32f57bf679cb7148835fd16ddc7ce2908a70d8"
	projectID           = "event-worker-test"
	emulatorHostVar     = "PUBSUB_EMULATOR_HOST"
	minimumBackoff      = time.Second
	maximumBackoff      = 10 * time.Second
	maxDeliveryAttempts = 5
	deliveryTimeout     = 20 * time.Second
)

func TestMain(m *testing.M) {
	flag.Parse()

	if testing.Short() {
		os.Exit(m.Run())
	}

	os.Exit(runWithEmulator(m))
}

func runWithEmulator(m *testing.M) int {
	ctx := context.Background()

	image := os.Getenv("PUBSUB_TEST_IMAGE")
	if image == "" {
		image = defaultImage
	}

	container, err := gcloudpubsub.Run(ctx, image, gcloudpubsub.WithProjectID(projectID))

	defer func() {
		if container != nil {
			_ = testcontainers.TerminateContainer(container)
		}
	}()

	if err != nil {
		fmt.Fprintf(os.Stderr, "start %s: %v\n", image, err)

		return 1
	}

	if err := os.Setenv(emulatorHostVar, container.URI()); err != nil {
		fmt.Fprintf(os.Stderr, "set %s: %v\n", emulatorHostVar, err)

		return 1
	}

	return m.Run()
}

func requireEmulator(t *testing.T) {
	t.Helper()

	if testing.Short() {
		t.Skip("integration test: needs Docker")
	}
}

type resources struct {
	config               pubsub.Config
	deadLetterSubscriber string
}

func provision(t *testing.T) resources {
	t.Helper()

	admin := adminClient(t)
	ctx := context.WithoutCancel(t.Context())
	suffix := resourceSuffix(t)

	topic := "projects/" + projectID + "/topics/events-" + suffix
	deadLetterTopic := "projects/" + projectID + "/topics/dlq-" + suffix
	subscription := "projects/" + projectID + "/subscriptions/worker-" + suffix
	deadLetterSubscription := "projects/" + projectID + "/subscriptions/dlq-reader-" + suffix

	for _, name := range []string{topic, deadLetterTopic} {
		if _, err := admin.TopicAdminClient.CreateTopic(ctx, &pubsubpb.Topic{Name: name}); err != nil {
			t.Fatalf("CreateTopic(%s) error = %v, want nil", name, err)
		}
	}

	if _, err := admin.SubscriptionAdminClient.CreateSubscription(ctx, workerSubscription(subscription, topic, deadLetterTopic)); err != nil {
		t.Fatalf("CreateSubscription(%s) error = %v, want nil", subscription, err)
	}

	if _, err := admin.SubscriptionAdminClient.CreateSubscription(ctx, &pubsubpb.Subscription{Name: deadLetterSubscription, Topic: deadLetterTopic}); err != nil {
		t.Fatalf("CreateSubscription(%s) error = %v, want nil", deadLetterSubscription, err)
	}

	t.Cleanup(func() {
		for _, name := range []string{subscription, deadLetterSubscription} {
			_ = admin.SubscriptionAdminClient.DeleteSubscription(ctx, &pubsubpb.DeleteSubscriptionRequest{Subscription: name})
		}

		for _, name := range []string{topic, deadLetterTopic} {
			_ = admin.TopicAdminClient.DeleteTopic(ctx, &pubsubpb.DeleteTopicRequest{Topic: name})
		}
	})

	return resources{
		config: pubsub.Config{
			ProjectID:              projectID,
			Subscription:           subscription,
			Topic:                  topic,
			DeadLetterTopic:        deadLetterTopic,
			MaxOutstandingMessages: 4,
			MaxExtension:           time.Minute,
			ReceiveRetryDelay:      100 * time.Millisecond,
		},
		deadLetterSubscriber: deadLetterSubscription,
	}
}

func workerSubscription(name, topic, deadLetterTopic string) *pubsubpb.Subscription {
	return &pubsubpb.Subscription{
		Name:               name,
		Topic:              topic,
		AckDeadlineSeconds: 10,
		RetryPolicy: &pubsubpb.RetryPolicy{
			MinimumBackoff: durationpb.New(minimumBackoff),
			MaximumBackoff: durationpb.New(maximumBackoff),
		},
		DeadLetterPolicy: &pubsubpb.DeadLetterPolicy{
			DeadLetterTopic:     deadLetterTopic,
			MaxDeliveryAttempts: maxDeliveryAttempts,
		},
	}
}

func adminClient(t *testing.T) *pubsubv2.Client {
	t.Helper()

	client, err := pubsubv2.NewClient(context.WithoutCancel(t.Context()), projectID)
	if err != nil {
		t.Fatalf("pubsub.NewClient() error = %v, want nil", err)
	}

	t.Cleanup(func() { _ = client.Close() })

	return client
}

func resourceSuffix(t *testing.T) string {
	t.Helper()

	replacer := strings.NewReplacer("/", "-", " ", "-", "_", "-")

	return fmt.Sprintf("%s-%d", strings.ToLower(replacer.Replace(t.Name())), time.Now().UnixNano())
}

func newPair(t *testing.T, cfg pubsub.Config) (*pubsub.Subscriber, *pubsub.Publisher) {
	t.Helper()

	subscriber, err := pubsub.NewSubscriber(t.Context(), cfg, quietLogger())
	if err != nil {
		t.Fatalf("NewSubscriber() error = %v, want nil", err)
	}

	publisher, err := pubsub.NewPublisher(t.Context(), cfg)
	if err != nil {
		_ = subscriber.Close()

		t.Fatalf("NewPublisher() error = %v, want nil", err)
	}

	t.Cleanup(func() {
		if err := subscriber.Close(); err != nil {
			t.Errorf("Subscriber.Close() error = %v, want nil", err)
		}

		if err := publisher.Close(); err != nil {
			t.Errorf("Publisher.Close() error = %v, want nil", err)
		}
	})

	return subscriber, publisher
}

type session struct {
	deliveries chan broker.Delivery
	finished   chan error
	cancel     context.CancelFunc
	stopOnce   sync.Once
}

func startSubscribe(t *testing.T, subscriber *pubsub.Subscriber) *session {
	t.Helper()

	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))

	running := &session{
		deliveries: make(chan broker.Delivery),
		finished:   make(chan error, 1),
		cancel:     cancel,
	}

	go func() {
		running.finished <- subscriber.Subscribe(ctx, running.deliveries)
	}()

	t.Cleanup(func() { running.stop(t) })

	return running
}

func (s *session) stop(t *testing.T) {
	t.Helper()

	s.stopOnce.Do(func() {
		s.cancel()

		select {
		case err := <-s.finished:
			if err != nil {
				t.Errorf("Subscribe() after cancel = %v, want nil", err)
			}
		case <-time.After(deliveryTimeout):
			t.Errorf("Subscribe() did not return within %v of cancel", deliveryTimeout)
		}
	})
}

func (s *session) next(t *testing.T) broker.Delivery {
	t.Helper()

	select {
	case received := <-s.deliveries:
		return received
	case <-time.After(deliveryTimeout):
		t.Fatalf("no delivery within %v", deliveryTimeout)

		return nil
	}
}

func (s *session) none(t *testing.T, window time.Duration) {
	t.Helper()

	select {
	case received := <-s.deliveries:
		t.Errorf("unexpected delivery of %s within %v", received.Message().Body, window)
	case <-time.After(window):
	}
}

func publish(t *testing.T, publisher *pubsub.Publisher, body string) {
	t.Helper()

	if err := publisher.Publish(t.Context(), broker.Message{Body: []byte(body)}); err != nil {
		t.Fatalf("Publish() error = %v, want nil", err)
	}
}

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
