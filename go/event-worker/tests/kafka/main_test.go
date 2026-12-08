package kafka_test

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
	"github.com/vinnedev/boilerplates/go/event-worker/services/broker/kafka"
)

const (
	defaultImage   = "apache/kafka:4.4.0@sha256:833b867a9585a141da455dc2b57431c65cbccb27f11c91f694444cca9f777e0f"
	brokerPort     = "9092/tcp"
	startScript    = "/tmp/advertise.sh"
	startCommand   = "while [ ! -f " + startScript + " ]; do sleep 0.1; done; exec sh " + startScript
	startTemplate  = "export KAFKA_ADVERTISED_LISTENERS=PLAINTEXT://%s\nexec /etc/kafka/docker/run\n"
	deliveryWait   = 20 * time.Second
	silenceWait    = 750 * time.Millisecond
	commitInterval = 100 * time.Millisecond
)

var brokerAddress string

func TestMain(m *testing.M) {
	flag.Parse()

	if testing.Short() {
		os.Exit(m.Run())
	}

	os.Exit(runWithBroker(m))
}

func runWithBroker(m *testing.M) int {
	ctx := context.Background()

	image := os.Getenv("KAFKA_TEST_IMAGE")
	if image == "" {
		image = defaultImage
	}

	container, err := testcontainers.Run(ctx, image,
		testcontainers.WithExposedPorts(brokerPort),
		testcontainers.WithEnv(map[string]string{
			"KAFKA_NODE_ID":                                  "1",
			"KAFKA_PROCESS_ROLES":                            "broker,controller",
			"KAFKA_LISTENERS":                                "PLAINTEXT://0.0.0.0:9092,CONTROLLER://0.0.0.0:9093",
			"KAFKA_CONTROLLER_LISTENER_NAMES":                "CONTROLLER",
			"KAFKA_LISTENER_SECURITY_PROTOCOL_MAP":           "CONTROLLER:PLAINTEXT,PLAINTEXT:PLAINTEXT",
			"KAFKA_CONTROLLER_QUORUM_VOTERS":                 "1@localhost:9093",
			"KAFKA_OFFSETS_TOPIC_REPLICATION_FACTOR":         "1",
			"KAFKA_TRANSACTION_STATE_LOG_REPLICATION_FACTOR": "1",
			"KAFKA_TRANSACTION_STATE_LOG_MIN_ISR":            "1",
			"KAFKA_GROUP_INITIAL_REBALANCE_DELAY_MS":         "0",
			"KAFKA_AUTO_CREATE_TOPICS_ENABLE":                "false",
		}),
		testcontainers.WithEntrypoint("sh"),
		testcontainers.WithCmd("-c", startCommand),
		testcontainers.WithAdditionalLifecycleHooks(testcontainers.ContainerLifecycleHooks{
			PostStarts: []testcontainers.ContainerHook{advertiseMappedPort},
		}),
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

	endpoint, err := container.PortEndpoint(ctx, brokerPort, "")
	if err != nil {
		fmt.Fprintf(os.Stderr, "broker endpoint: %v\n", err)

		return 1
	}

	brokerAddress = endpoint

	return m.Run()
}

func advertiseMappedPort(ctx context.Context, container testcontainers.Container) error {
	if err := wait.ForMappedPort(brokerPort).WaitUntilReady(ctx, container); err != nil {
		return fmt.Errorf("wait for mapped port: %w", err)
	}

	endpoint, err := container.PortEndpoint(ctx, brokerPort, "")
	if err != nil {
		return fmt.Errorf("broker endpoint: %w", err)
	}

	if err := container.CopyToContainer(ctx, fmt.Appendf(nil, startTemplate, endpoint), startScript, 0o755); err != nil {
		return fmt.Errorf("copy start script: %w", err)
	}

	return wait.ForLog("Kafka Server started").WithStartupTimeout(2*time.Minute).WaitUntilReady(ctx, container)
}

func requireBroker(t *testing.T) {
	t.Helper()

	if testing.Short() {
		t.Skip("integration test: needs Docker")
	}
}

func topicName(t *testing.T) string {
	t.Helper()

	replacer := strings.NewReplacer("/", ".", " ", "_", "#", "-")

	return fmt.Sprintf("%s.%d", replacer.Replace(t.Name()), time.Now().UnixNano())
}

func baseConfig(topic string) kafka.Config {
	return kafka.Config{
		Brokers:         []string{brokerAddress},
		Topic:           topic,
		RetryTopic:      topic + ".retry",
		DeadLetterTopic: topic + ".dlq",
		GroupID:         topic + ".group",
		ClientID:        "contract",
		MaxInFlight:     4,
		CommitInterval:  commitInterval,
		SettleTimeout:   5 * time.Second,
		ReconnectDelay:  200 * time.Millisecond,
		MaxRetryDelay:   30 * time.Second,
	}
}

func testConfig(t *testing.T, partitions int32) kafka.Config {
	t.Helper()

	cfg := baseConfig(topicName(t))

	createTopics(t, partitions, cfg.Topic, cfg.RetryTopic, cfg.DeadLetterTopic)

	return cfg
}

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func rawClient(t *testing.T, options ...kgo.Opt) *kgo.Client {
	t.Helper()

	client, err := kgo.NewClient(append([]kgo.Opt{kgo.SeedBrokers(brokerAddress)}, options...)...)
	if err != nil {
		t.Fatalf("kgo.NewClient() error = %v, want nil", err)
	}

	t.Cleanup(client.Close)

	return client
}

func createTopics(t *testing.T, partitions int32, topics ...string) {
	t.Helper()

	request := kmsg.NewPtrCreateTopicsRequest()

	for _, topic := range topics {
		entry := kmsg.NewCreateTopicsRequestTopic()
		entry.Topic = topic
		entry.NumPartitions = partitions
		entry.ReplicationFactor = 1

		request.Topics = append(request.Topics, entry)
	}

	response, err := request.RequestWith(t.Context(), rawClient(t))
	if err != nil {
		t.Fatalf("create topics %v: %v", topics, err)
	}

	for _, created := range response.Topics {
		if err := kerr.ErrorForCode(created.ErrorCode); err != nil {
			t.Fatalf("create topic %q: %v", created.Topic, err)
		}
	}
}

func newPair(t *testing.T, cfg kafka.Config) (*kafka.Subscriber, *kafka.Publisher) {
	t.Helper()

	subscriber := newSubscriber(t, cfg)

	publisher, err := kafka.NewPublisher(cfg)
	if err != nil {
		t.Fatalf("NewPublisher() error = %v, want nil", err)
	}

	t.Cleanup(func() { _ = publisher.Close() })

	return subscriber, publisher
}

func newSubscriber(t *testing.T, cfg kafka.Config) *kafka.Subscriber {
	t.Helper()

	subscriber, err := kafka.NewSubscriber(cfg, quietLogger())
	if err != nil {
		t.Fatalf("NewSubscriber() error = %v, want nil", err)
	}

	t.Cleanup(func() { _ = subscriber.Close() })

	return subscriber
}

type stream struct {
	deliveries chan broker.Delivery
	finished   chan error
	cancel     context.CancelFunc
}

func startStream(t *testing.T, subscriber *kafka.Subscriber) *stream {
	t.Helper()

	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))

	started := &stream{
		deliveries: make(chan broker.Delivery),
		finished:   make(chan error, 1),
		cancel:     cancel,
	}

	go func() {
		started.finished <- subscriber.Subscribe(ctx, started.deliveries)
	}()

	t.Cleanup(func() { started.stop(t) })

	return started
}

func (s *stream) next(t *testing.T) broker.Delivery {
	t.Helper()

	select {
	case received := <-s.deliveries:
		return received
	case <-time.After(deliveryWait):
		t.Fatalf("no delivery within %v", deliveryWait)

		return nil
	}
}

func (s *stream) expectSilence(t *testing.T) {
	t.Helper()

	select {
	case received := <-s.deliveries:
		t.Errorf("unexpected delivery %s with body %s", received.Message().ID, received.Message().Body)
	case <-time.After(silenceWait):
	}
}

func (s *stream) stop(t *testing.T) {
	t.Helper()

	if s.cancel == nil {
		return
	}

	s.cancel()
	s.cancel = nil

	select {
	case err := <-s.finished:
		if err != nil {
			t.Errorf("Subscribe() after cancel = %v, want nil", err)
		}
	case <-time.After(deliveryWait):
		t.Errorf("Subscribe() did not return within %v after cancel", deliveryWait)
	}
}

func produceRaw(t *testing.T, records ...*kgo.Record) {
	t.Helper()

	producer := rawClient(t, kgo.RecordPartitioner(kgo.ManualPartitioner()))

	if err := producer.ProduceSync(t.Context(), records...).FirstErr(); err != nil {
		t.Fatalf("ProduceSync() error = %v, want nil", err)
	}
}

func readRecords(t *testing.T, topic string, count int) []*kgo.Record {
	t.Helper()

	consumer := rawClient(t, kgo.ConsumeTopics(topic))

	ctx, cancel := context.WithTimeout(t.Context(), deliveryWait)
	defer cancel()

	var records []*kgo.Record

	for len(records) < count {
		fetches := consumer.PollRecords(ctx, count-len(records))
		if err := fetches.Err(); err != nil {
			t.Fatalf("read %d records from %q: got %d, error %v", count, topic, len(records), err)
		}

		records = append(records, fetches.Records()...)
	}

	return records
}

func headerValues(record *kgo.Record) map[string]string {
	values := make(map[string]string, len(record.Headers))

	for _, header := range record.Headers {
		values[header.Key] = string(header.Value)
	}

	return values
}

func publish(t *testing.T, publisher *kafka.Publisher, message broker.Message) {
	t.Helper()

	if err := publisher.Publish(t.Context(), message); err != nil {
		t.Fatalf("Publish() error = %v, want nil", err)
	}
}

func ack(t *testing.T, received broker.Delivery) {
	t.Helper()

	if err := received.Ack(t.Context()); err != nil {
		t.Fatalf("Ack() error = %v, want nil", err)
	}
}
