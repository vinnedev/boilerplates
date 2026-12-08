package sqs_test

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	awssqs "github.com/aws/aws-sdk-go-v2/service/sqs"
	sqstypes "github.com/aws/aws-sdk-go-v2/service/sqs/types"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
	"github.com/vinnedev/boilerplates/go/event-worker/services/broker/sqs"
)

const (
	defaultImage  = "softwaremill/elasticmq-native:1.7.1@sha256:e4580ab9ad1bd5cd37b4ba04911bc5ccc8cd2d9ab4de56ece65acee71c24e05c"
	emulatorPort  = "9324/tcp"
	testRegion    = "us-east-1"
	queueNameTail = 9
	maxQueueName  = 80 - len("-") - queueNameTail - len("-dlq") - len(".fifo")

	deliveryTimeout = 15 * time.Second
)

var emulatorEndpoint string

var emulatorEnvironment = map[string]string{
	"AWS_ACCESS_KEY_ID":         "emulator",
	"AWS_SECRET_ACCESS_KEY":     "emulator",
	"AWS_EC2_METADATA_DISABLED": "true",
}

func TestMain(m *testing.M) {
	flag.Parse()

	if testing.Short() {
		os.Exit(m.Run())
	}

	os.Exit(runWithEmulator(m))
}

func runWithEmulator(m *testing.M) int {
	ctx := context.Background()

	if err := isolateCredentials(); err != nil {
		fmt.Fprintf(os.Stderr, "isolate credentials: %v\n", err)

		return 1
	}

	image := os.Getenv("SQS_TEST_IMAGE")
	if image == "" {
		image = defaultImage
	}

	container, err := testcontainers.Run(ctx, image,
		testcontainers.WithExposedPorts(emulatorPort),
		testcontainers.WithWaitStrategy(
			wait.ForHTTP("/?Action=ListQueues").WithPort(emulatorPort).WithStartupTimeout(2*time.Minute),
		),
	)

	defer func() {
		if container != nil {
			_ = testcontainers.TerminateContainer(container)
		}
	}()

	if err != nil {
		fmt.Fprintf(os.Stderr, "start %s: %v\n", image, err)

		return 1
	}

	endpoint, err := container.PortEndpoint(ctx, emulatorPort, "http")
	if err != nil {
		fmt.Fprintf(os.Stderr, "emulator endpoint: %v\n", err)

		return 1
	}

	emulatorEndpoint = endpoint

	return m.Run()
}

func isolateCredentials() error {
	for _, name := range []string{"AWS_SESSION_TOKEN", "AWS_PROFILE", "AWS_DEFAULT_PROFILE"} {
		if err := os.Unsetenv(name); err != nil {
			return err
		}
	}

	for name, value := range emulatorEnvironment {
		if err := os.Setenv(name, value); err != nil {
			return err
		}
	}

	return nil
}

func requireEmulator(t *testing.T) {
	t.Helper()

	if testing.Short() {
		t.Skip("integration test: needs Docker")
	}
}

func queueName(t *testing.T) string {
	t.Helper()

	replacer := strings.NewReplacer("/", "-", " ", "_", ".", "-")
	name := replacer.Replace(t.Name())

	if len(name) > maxQueueName {
		name = name[len(name)-maxQueueName:]
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	return name + "-" + suffix[len(suffix)-queueNameTail:]
}

func adminClient(t *testing.T) *awssqs.Client {
	t.Helper()

	awsConfig, err := awsconfig.LoadDefaultConfig(t.Context(), awsconfig.WithRegion(testRegion))
	if err != nil {
		t.Fatalf("LoadDefaultConfig() error = %v, want nil", err)
	}

	return awssqs.NewFromConfig(awsConfig, func(options *awssqs.Options) {
		options.BaseEndpoint = aws.String(emulatorEndpoint)
	})
}

func createQueue(t *testing.T, client *awssqs.Client, name string, attributes map[string]string) string {
	t.Helper()

	output, err := client.CreateQueue(t.Context(), &awssqs.CreateQueueInput{
		QueueName:  aws.String(name),
		Attributes: attributes,
	})
	if err != nil {
		t.Fatalf("CreateQueue(%q) error = %v, want nil", name, err)
	}

	return aws.ToString(output.QueueUrl)
}

func testConfig(t *testing.T, fifo bool) sqs.Config {
	t.Helper()

	client := adminClient(t)
	name := queueName(t)
	suffix := ""
	attributes := map[string]string{}
	maxMessages := 4

	if fifo {
		suffix = ".fifo"
		attributes = map[string]string{"FifoQueue": "true"}
		maxMessages = 1
	}

	return sqs.Config{
		QueueURL:           createQueue(t, client, name+suffix, attributes),
		DeadLetterQueueURL: createQueue(t, client, name+"-dlq"+suffix, attributes),
		Region:             testRegion,
		Endpoint:           emulatorEndpoint,
		WaitTime:           time.Second,
		VisibilityTimeout:  30 * time.Second,
		MaxMessages:        maxMessages,
		ProcessingTimeout:  10 * time.Second,
		ReceiveErrorDelay:  100 * time.Millisecond,
		DeadLetterBackoff:  time.Second,
	}
}

func newPair(t *testing.T, cfg sqs.Config) (*sqs.Subscriber, *sqs.Publisher) {
	t.Helper()

	subscriber, err := sqs.NewSubscriber(t.Context(), cfg, quietLogger())
	if err != nil {
		t.Fatalf("NewSubscriber() error = %v, want nil", err)
	}

	publisher, err := sqs.NewPublisher(t.Context(), cfg)
	if err != nil {
		t.Fatalf("NewPublisher() error = %v, want nil", err)
	}

	t.Cleanup(func() {
		_ = subscriber.Close()
		_ = publisher.Close()
	})

	return subscriber, publisher
}

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

type subscription struct {
	deliveries chan broker.Delivery
	finished   chan error
	cancel     context.CancelFunc
}

func subscribe(t *testing.T, subscriber *sqs.Subscriber) *subscription {
	t.Helper()

	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))

	stream := &subscription{
		deliveries: make(chan broker.Delivery),
		finished:   make(chan error, 1),
		cancel:     cancel,
	}

	go func() {
		stream.finished <- subscriber.Subscribe(ctx, stream.deliveries)
	}()

	t.Cleanup(func() {
		if err := stream.stop(t); err != nil {
			t.Errorf("Subscribe() after cancel = %v, want nil", err)
		}
	})

	return stream
}

func (s *subscription) next(t *testing.T) broker.Delivery {
	t.Helper()

	select {
	case received := <-s.deliveries:
		return received
	case <-time.After(deliveryTimeout):
		t.Fatalf("no delivery within %v", deliveryTimeout)

		return nil
	}
}

func (s *subscription) stop(t *testing.T) error {
	t.Helper()

	s.cancel()

	select {
	case err := <-s.finished:
		s.finished <- err

		return err
	case <-time.After(15 * time.Second):
		t.Fatal("Subscribe() did not return within 15s of cancel")

		return nil
	}
}

func publish(t *testing.T, publisher *sqs.Publisher, message broker.Message) {
	t.Helper()

	if err := publisher.Publish(t.Context(), message); err != nil {
		t.Fatalf("Publish() error = %v, want nil", err)
	}
}

func queueDepth(t *testing.T, client *awssqs.Client, queueURL string) (int, int) {
	t.Helper()

	visible := sqstypes.QueueAttributeNameApproximateNumberOfMessages
	hidden := sqstypes.QueueAttributeNameApproximateNumberOfMessagesNotVisible

	output, err := client.GetQueueAttributes(t.Context(), &awssqs.GetQueueAttributesInput{
		QueueUrl:       aws.String(queueURL),
		AttributeNames: []sqstypes.QueueAttributeName{visible, hidden},
	})
	if err != nil {
		t.Fatalf("GetQueueAttributes(%q) error = %v, want nil", queueURL, err)
	}

	return count(t, output.Attributes[string(visible)]), count(t, output.Attributes[string(hidden)])
}

func count(t *testing.T, value string) int {
	t.Helper()

	parsed, err := strconv.Atoi(value)
	if err != nil {
		t.Fatalf("queue attribute %q is not a number: %v", value, err)
	}

	return parsed
}
