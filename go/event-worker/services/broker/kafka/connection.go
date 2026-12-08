package kafka

import (
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/sasl"
	"github.com/twmb/franz-go/pkg/sasl/plain"
	"github.com/twmb/franz-go/pkg/sasl/scram"
)

const (
	fetchMaxBytes       int32 = 1 << 20
	maxDecompressBytes        = 16 << 20
	fetchMaxWait              = 500 * time.Millisecond
	minRebalanceTimeout       = time.Minute
)

var saslMechanisms = map[string]func(username, password string) sasl.Mechanism{
	saslPlain: func(username, password string) sasl.Mechanism {
		return plain.Auth{User: username, Pass: password}.AsMechanism()
	},
	"SCRAM-SHA-256": func(username, password string) sasl.Mechanism {
		return scram.Auth{User: username, Pass: password}.AsSha256Mechanism()
	},
	"SCRAM-SHA-512": func(username, password string) sasl.Mechanism {
		return scram.Auth{User: username, Pass: password}.AsSha512Mechanism()
	},
}

var logLevels = map[kgo.LogLevel]slog.Level{
	kgo.LogLevelError: slog.LevelError,
	kgo.LogLevelWarn:  slog.LevelWarn,
	kgo.LogLevelInfo:  slog.LevelInfo,
	kgo.LogLevelDebug: slog.LevelDebug,
}

type clientLogger struct {
	logger *slog.Logger
}

func (l clientLogger) Level() kgo.LogLevel {
	return kgo.LogLevelWarn
}

func (l clientLogger) Log(level kgo.LogLevel, message string, keyvals ...any) {
	l.logger.Log(context.Background(), logLevels[level], "kafka client: "+message, keyvals...)
}

type groupHooks struct {
	assigned func(ctx context.Context, client *kgo.Client, assignment map[string][]int32)
	revoked  func(ctx context.Context, client *kgo.Client, assignment map[string][]int32)
	lost     func(ctx context.Context, client *kgo.Client, assignment map[string][]int32)
	blocked  func(ctx context.Context, client *kgo.Client)
}

func newProducer(cfg Config, logger *slog.Logger) (*kgo.Client, error) {
	options := append(sharedOptions(cfg, logger),
		kgo.RequiredAcks(kgo.AllISRAcks()),
		kgo.ProducerLinger(0),
	)

	client, err := kgo.NewClient(options...)
	if err != nil {
		return nil, fmt.Errorf("create kafka producer: %w", err)
	}

	return client, nil
}

func newConsumer(cfg Config, logger *slog.Logger, hooks groupHooks) (*kgo.Client, error) {
	options := append(sharedOptions(cfg, logger),
		kgo.ConsumerGroup(cfg.GroupID),
		kgo.ConsumeTopics(cfg.Topic, cfg.RetryTopic),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		kgo.DisableAutoCommit(),
		kgo.BlockRebalanceOnPoll(),
		kgo.RebalanceTimeout(max(minRebalanceTimeout, 3*cfg.SettleTimeout)),
		kgo.FetchMaxBytes(fetchMaxBytes),
		kgo.FetchMaxPartitionBytes(fetchMaxBytes),
		kgo.FetchMaxWait(fetchMaxWait),
		kgo.MaxDecompressBatchBytes(maxDecompressBytes),
		kgo.OnPartitionsAssigned(hooks.assigned),
		kgo.OnPartitionsRevoked(hooks.revoked),
		kgo.OnPartitionsLost(hooks.lost),
		kgo.OnPartitionsCallbackBlocked(hooks.blocked),
	)

	client, err := kgo.NewClient(options...)
	if err != nil {
		return nil, fmt.Errorf("create kafka consumer: %w", err)
	}

	return client, nil
}

func sharedOptions(cfg Config, logger *slog.Logger) []kgo.Opt {
	options := []kgo.Opt{
		kgo.SeedBrokers(cfg.Brokers...),
		kgo.ClientID(cfg.ClientID),
	}

	if logger != nil {
		options = append(options, kgo.WithLogger(clientLogger{logger: logger}))
	}

	if cfg.AutoCreateTopics {
		options = append(options, kgo.AllowAutoTopicCreation())
	}

	if cfg.TLS {
		options = append(options, kgo.DialTLSConfig(&tls.Config{MinVersion: tls.VersionTLS12}))
	}

	if mechanism, ok := saslMechanisms[cfg.SASLMechanism]; ok {
		options = append(options, kgo.SASL(mechanism(cfg.SASLUsername, cfg.SASLPassword)))
	}

	return options
}

func produce(ctx context.Context, client *kgo.Client, record *kgo.Record, confirm func(error) error) error {
	confirmed := make(chan error, 1)

	client.Produce(ctx, record, func(_ *kgo.Record, err error) {
		confirmed <- confirm(err)
	})

	select {
	case err := <-confirmed:
		return err
	case <-ctx.Done():
		return fmt.Errorf("await ack from %q: %w", record.Topic, ctx.Err())
	}
}
