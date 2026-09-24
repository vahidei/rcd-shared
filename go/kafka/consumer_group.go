package kafka

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/vahidei/rcd-shared/go/observability"
)

// Default tuning applied to every consumer of a group unless the group config or
// the consumer spec overrides it. These values keep the at-least-once behaviour
// of manually committed offsets while still batching reads.
const (
	// DefaultMinBytes is the minimum amount of data a fetch waits for.
	DefaultMinBytes int = 10e3
	// DefaultMaxBytes caps the size of a single fetch.
	DefaultMaxBytes int = 10e6
	// DefaultMaxWait bounds how long a fetch waits before it returns.
	DefaultMaxWait time.Duration = 2 * time.Second
	// DefaultCommitInterval makes every consumer commit its offsets manually,
	// right after its handler succeeded. That is the safest at-least-once
	// default: a failed handler leaves the offset uncommitted, so the message is
	// retried instead of being silently dropped.
	DefaultCommitInterval time.Duration = 0
)

// MessageHandler processes the payload of a single Kafka message.
//
// Returning a non-nil error keeps the offset uncommitted when the consumer runs
// in manual commit mode (the default), so the message is redelivered instead of
// being lost.
type MessageHandler func(ctx context.Context, value []byte) error

// ConsumerSpec describes one dedicated topic consumer: which topic to read,
// which handler owns its messages, and which consumer group it belongs to.
//
// A spec is normally created with Consume or ConsumeWithGroup. The remaining
// fields only need to be set for advanced use cases.
type ConsumerSpec struct {
	// Topic is the Kafka topic this consumer reads from. Required.
	Topic string
	// GroupIDSuffix is appended to the group id of the ConsumerGroupConfig to
	// build the group id of this consumer. Consume derives it from the topic
	// when it is left empty.
	GroupIDSuffix string
	// Handler owns every message of Topic. Required.
	Handler MessageHandler

	// GroupID overrides the derived group id completely. Every consumer in a
	// group must still use a distinct group id, because each topic is consumed
	// independently.
	GroupID string

	// Optional per-consumer overrides. Zero values inherit the group config
	// (which itself falls back to the Default* values).
	MinBytes       int
	MaxBytes       int
	MaxWait        time.Duration
	CommitInterval time.Duration
}

// Consume builds a ConsumerSpec for the given topic and handler. The consumer
// group suffix is derived from the topic name, so every topic automatically gets
// its own group (for example "cast.subscriptions.upserted" belongs to the group
// "<base-group>_cast_subscriptions_upserted").
func Consume(topic string, handler MessageHandler) ConsumerSpec {
	return ConsumerSpec{
		Topic:         topic,
		GroupIDSuffix: GroupSuffixFor(topic),
		Handler:       handler,
	}
}

// ConsumeWithGroup builds a ConsumerSpec with an explicit consumer group suffix,
// for consumers that must not follow the suffix derived from their topic.
func ConsumeWithGroup(topic, groupIDSuffix string, handler MessageHandler) ConsumerSpec {
	return ConsumerSpec{
		Topic:         topic,
		GroupIDSuffix: groupIDSuffix,
		Handler:       handler,
	}
}

// validate reports why a spec cannot be turned into a running consumer.
func (s ConsumerSpec) validate() error {
	if s.Topic == "" {
		return errors.New("kafka: consumer spec has an empty topic")
	}
	if s.Handler == nil {
		return fmt.Errorf("kafka: consumer for topic %q has no handler", s.Topic)
	}
	if s.GroupIDSuffix == "" && s.GroupID == "" {
		return fmt.Errorf("kafka: consumer for topic %q has no consumer group", s.Topic)
	}
	return nil
}

// GroupSuffixFor derives a stable consumer group id suffix from a topic name,
// for example "cast.subscriptions.upserted" becomes
// "cast_subscriptions_upserted".
func GroupSuffixFor(topic string) string {
	var b strings.Builder
	b.Grow(len(topic))
	previousUnderscore := false
	for _, r := range topic {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			previousUnderscore = false
			continue
		}
		if previousUnderscore || b.Len() == 0 {
			continue
		}
		b.WriteByte('_')
		previousUnderscore = true
	}
	return strings.Trim(b.String(), "_")
}

// BuildGroupID joins a base group id and a suffix into a single group id.
func BuildGroupID(base, suffix string) string {
	switch {
	case base == "":
		return suffix
	case suffix == "":
		return base
	default:
		return base + "_" + suffix
	}
}

// ConsumerGroupConfig holds the Kafka connection settings shared by every
// consumer of a group plus the defaults applied to each of them.
type ConsumerGroupConfig struct {
	// Config carries the security settings (TLS/SASL) of the connection.
	Config
	// Brokers is the bootstrap list of the Kafka cluster.
	Brokers []string
	// GroupID is the base consumer group id. Each consumer appends its own
	// suffix to it, so every topic keeps its own offsets.
	GroupID string

	// Defaults for the consumers of this group; zero values fall back to the
	// Default* constants of this package.
	MinBytes       int
	MaxBytes       int
	MaxWait        time.Duration
	CommitInterval time.Duration
}

// withDefaults returns a copy of the config with the Default* values applied to
// every unset tuning field.
func (c ConsumerGroupConfig) withDefaults() ConsumerGroupConfig {
	c.MinBytes = firstPositive(c.MinBytes, DefaultMinBytes)
	c.MaxBytes = firstPositive(c.MaxBytes, DefaultMaxBytes)
	c.MaxWait = firstPositiveDuration(c.MaxWait, DefaultMaxWait)
	if c.CommitInterval < 0 {
		c.CommitInterval = DefaultCommitInterval
	}
	return c
}

// ConsumerGroup owns one TopicConsumer per registered ConsumerSpec and runs them
// concurrently. It is the single entry point that turns a list of
// (topic, handler) pairs into running consumers.
type ConsumerGroup struct {
	consumers []*TopicConsumer
	log       *slog.Logger

	closeOnce sync.Once
	closeErr  error
}

// NewConsumerGroup creates one TopicConsumer per spec.
//
// Every spec must have a topic, a handler and a distinct consumer group, so
// misconfiguration fails at start-up instead of at the first consumed message.
func NewConsumerGroup(cfg ConsumerGroupConfig, log *slog.Logger, obs *observability.Observability, specs ...ConsumerSpec) (*ConsumerGroup, error) {
	if len(specs) == 0 {
		return nil, errors.New("kafka: consumer group requires at least one consumer spec")
	}
	if log == nil {
		log = slog.Default()
	}

	cfg = cfg.withDefaults()

	consumers := make([]*TopicConsumer, 0, len(specs))
	seenTopics := make(map[string]struct{}, len(specs))
	seenGroups := make(map[string]struct{}, len(specs))

	fail := func(err error) (*ConsumerGroup, error) {
		for _, consumer := range consumers {
			_ = consumer.Close()
		}
		return nil, err
	}

	for _, spec := range specs {
		if _, ok := seenTopics[spec.Topic]; ok && spec.Topic != "" {
			return fail(fmt.Errorf("kafka: topic %q is registered by more than one consumer of the same group", spec.Topic))
		}

		consumer, err := NewTopicConsumer(cfg, spec, log, obs)
		if err != nil {
			return fail(err)
		}

		if _, ok := seenGroups[consumer.GroupID()]; ok {
			return fail(fmt.Errorf("kafka: consumer group id %q is used by more than one consumer", consumer.GroupID()))
		}

		seenTopics[consumer.Topic()] = struct{}{}
		seenGroups[consumer.GroupID()] = struct{}{}
		consumers = append(consumers, consumer)
	}

	return &ConsumerGroup{consumers: consumers, log: log}, nil
}

// Topics returns the topics consumed by the group.
func (g *ConsumerGroup) Topics() []string {
	topics := make([]string, 0, len(g.consumers))
	for _, consumer := range g.consumers {
		topics = append(topics, consumer.Topic())
	}
	return topics
}

// Consumers returns the consumers owned by the group, for example to log their
// consumer group ids or to inspect them in tests.
func (g *ConsumerGroup) Consumers() []*TopicConsumer {
	consumers := make([]*TopicConsumer, len(g.consumers))
	copy(consumers, g.consumers)
	return consumers
}

// Run starts every consumer in its own goroutine and blocks until all of them
// have stopped, which happens as soon as the context is canceled or the group is
// closed.
func (g *ConsumerGroup) Run(ctx context.Context) {
	g.log.InfoContext(ctx, "starting kafka consumer group",
		"topics", g.Topics(), "consumers", len(g.consumers))

	var wg sync.WaitGroup
	for _, consumer := range g.consumers {
		wg.Add(1)
		go func(consumer *TopicConsumer) {
			defer wg.Done()
			consumer.Run(ctx)
		}(consumer)
	}
	wg.Wait()

	g.log.InfoContext(ctx, "kafka consumer group stopped")
}

// Close stops every consumer of the group and releases their readers. It is safe
// to call more than once and from multiple goroutines.
func (g *ConsumerGroup) Close() error {
	g.closeOnce.Do(func() {
		errs := make([]error, 0, len(g.consumers))
		for _, consumer := range g.consumers {
			if err := consumer.Close(); err != nil {
				errs = append(errs, fmt.Errorf("topic %q: %w", consumer.Topic(), err))
			}
		}
		g.closeErr = errors.Join(errs...)
	})
	return g.closeErr
}
