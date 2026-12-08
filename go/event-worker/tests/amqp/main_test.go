package amqp_test

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker/amqp"
)

const defaultImage = "rabbitmq:4-management-alpine@sha256:74a59d9520d8b80f11871ba942e8a63645050b6500b5b74c22475c91ac4ad089"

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

	image := os.Getenv("AMQP_TEST_IMAGE")
	if image == "" {
		image = defaultImage
	}

	container, err := testcontainers.Run(ctx, image,
		testcontainers.WithExposedPorts("5672/tcp"),
		testcontainers.WithWaitStrategy(wait.ForListeningPort("5672/tcp").WithStartupTimeout(2*time.Minute)),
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

	endpoint, err := container.PortEndpoint(ctx, "5672/tcp", "")
	if err != nil {
		fmt.Fprintf(os.Stderr, "broker endpoint: %v\n", err)

		return 1
	}

	brokerAddress = endpoint

	return m.Run()
}

func requireBroker(t *testing.T) {
	t.Helper()

	if testing.Short() {
		t.Skip("integration test: needs Docker")
	}
}

func brokerURL(address string) string {
	return "amqp://guest:guest@" + address + "/"
}

func queueName(t *testing.T) string {
	t.Helper()

	replacer := strings.NewReplacer("/", ".", " ", "_")

	return fmt.Sprintf("%s.%d", replacer.Replace(t.Name()), time.Now().UnixNano())
}

func testConfig(t *testing.T, address string) amqp.Config {
	t.Helper()

	return amqp.Config{
		URL:             brokerURL(address),
		Queue:           queueName(t),
		ExchangeType:    "topic",
		ConsumerTag:     "contract",
		Prefetch:        4,
		Heartbeat:       5 * time.Second,
		ReconnectDelay:  100 * time.Millisecond,
		ConnectTimeout:  5 * time.Second,
		DeclareTopology: true,
	}
}

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

type proxy struct {
	listener net.Listener
	target   string
	mu       sync.Mutex
	active   []net.Conn
	group    sync.WaitGroup
}

func startProxy(t *testing.T, target string) *proxy {
	t.Helper()

	var listenConfig net.ListenConfig

	listener, err := listenConfig.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen proxy: %v", err)
	}

	relay := &proxy{listener: listener, target: target}

	relay.group.Go(relay.accept)

	t.Cleanup(func() {
		_ = listener.Close()

		relay.drop()
		relay.group.Wait()
	})

	return relay
}

func (p *proxy) address() string {
	return p.listener.Addr().String()
}

func (p *proxy) accept() {
	for {
		client, err := p.listener.Accept()
		if err != nil {
			return
		}

		var dialer net.Dialer

		upstream, err := dialer.DialContext(context.Background(), "tcp", p.target)
		if err != nil {
			_ = client.Close()

			continue
		}

		p.mu.Lock()
		p.active = append(p.active, client, upstream)
		p.mu.Unlock()

		p.group.Go(func() { relay(client, upstream) })
		p.group.Go(func() { relay(upstream, client) })
	}
}

func (p *proxy) drop() {
	p.mu.Lock()
	defer p.mu.Unlock()

	for _, connection := range p.active {
		_ = connection.Close()
	}

	p.active = nil
}

func relay(destination, source net.Conn) {
	_, _ = io.Copy(destination, source)
	_ = destination.Close()
}
