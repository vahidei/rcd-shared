package kafka

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	segmentio "github.com/segmentio/kafka-go"
	"github.com/vahidei/rcd-shared/go/observability"
	"go.opentelemetry.io/otel/trace"
)

// TopicConsumer consumes exactly one Kafka topic and delegates every message to
// the handler dedicated to that topic.
//
// Because a consumer never has to look inside the payload to know what it is
// dealing with, every event type can be consumed, scaled and monitored
// independently, and a failing handler can never block the consumers of the
// other topics.
type TopicConsumer struct {
	consumer     *Consumer
	topic        string
	groupID      string
	handler      MessageHandler
	manualCommit bool
	log          *slog.Logger

	closeOnce sync.Once
	closeErr  error
	// done is closed by Close so a Run that is not driven by the context can
	// still stop.
	done chan struct{}
}

// NewTopicConsumer creates the consumer described by spec, using the connection
// settings, the base group id and the tuning defaults of cfg.
//
// The consumer is not started: Run has to be called for that.
func NewTopicConsumer(cfg ConsumerGroupConfig, spec ConsumerSpec, log *slog.Logger, obs *observability.Observability) (*TopicConsumer, error) {
	if err := spec.validate(); err != nil {
		return nil, err
	}
	if log == nil {
		log = slog.Default()
	}

	cfg = cfg.withDefaults()

	groupID := BuildGroupID(cfg.GroupID, spec.GroupIDSuffix)
	if spec.GroupID != "" {
		groupID = spec.GroupID
	}
	if groupID == "" {
		return nil, fmt.Errorf("kafka: consumer for topic %q has no consumer group id", spec.Topic)
	}

	commitInterval := cfg.CommitInterval
	if spec.CommitInterval > 0 {
		commitInterval = spec.CommitInterval
	}

	consumer, err := NewConsumer(ConsumerConfig{
		Config:         cfg.Config,
		Brokers:        cfg.Brokers,
		Topic:          spec.Topic,
		GroupID:        groupID,
		MinBytes:       firstPositive(spec.MinBytes, cfg.MinBytes),
		MaxBytes:       firstPositive(spec.MaxBytes, cfg.MaxBytes),
		MaxWait:        firstPositiveDuration(spec.MaxWait, cfg.MaxWait),
		CommitInterval: commitInterval,
	}, obs)
	if err != nil {
		return nil, fmt.Errorf("kafka: failed to create consumer for topic %q: %w", spec.Topic, err)
	}

	return &TopicConsumer{
		consumer:     consumer,
		topic:        spec.Topic,
		groupID:      groupID,
		handler:      spec.Handler,
		manualCommit: commitInterval <= 0,
		log:          log.With("topic", spec.Topic, "group_id", groupID),
		done:         make(chan struct{}),
	}, nil
}

// Topic returns the Kafka topic consumed by this consumer.
func (c *TopicConsumer) Topic() string {
	return c.topic
}

// GroupID returns the consumer group id used by this consumer.
func (c *TopicConsumer) GroupID() string {
	return c.groupID
}

// Run starts the consumer loop. It is a blocking call that returns as soon as
// the context is canceled or the consumer is closed, and it closes the
// underlying reader on the way out.
func (c *TopicConsumer) Run(ctx context.Context) {
	c.log.InfoContext(ctx, "starting kafka consumer", "manual_commit", c.manualCommit)
	defer func() {
		if err := c.Close(); err != nil {
			c.log.ErrorContext(ctx, "failed to close kafka consumer", "error", err)
		}
		c.log.InfoContext(ctx, "kafka consumer stopped")
	}()

	for {
		select {
		case <-ctx.Done():
			return
		case <-c.done:
			return
		default:
		}

		start := time.Now()

		msg, msgCtx, span, err := c.consumer.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() != nil || c.isClosed() {
				return
			}
			c.log.ErrorContext(ctx, "failed to fetch message", "error", err)
			c.consumer.RecordMetrics(ctx, 0, time.Since(start), err)
			continue
		}

		c.process(msgCtx, msg, start, span)
	}
}

// process hands a single message to the handler and commits its offset in manual
// commit mode.
func (c *TopicConsumer) process(ctx context.Context, msg segmentio.Message, start time.Time, span trace.Span) {
	if err := c.handler(ctx, msg.Value); err != nil {
		c.log.ErrorContext(ctx, "failed to handle message",
			"error", err, "partition", msg.Partition, "offset", msg.Offset)
		c.consumer.RecordMetrics(ctx, len(msg.Value), time.Since(start), err)
		c.consumer.EndSpan(span, err)
		// The offset stays uncommitted in manual commit mode, so the message is
		// retried instead of being dropped. In auto commit mode the reader
		// commits on its own schedule.
		return
	}

	if c.manualCommit {
		if err := c.consumer.CommitMessages(ctx, msg); err != nil {
			c.log.ErrorContext(ctx, "failed to commit message",
				"error", err, "partition", msg.Partition, "offset", msg.Offset)
			c.consumer.RecordMetrics(ctx, len(msg.Value), time.Since(start), err)
			c.consumer.EndSpan(span, err)
			return
		}
	}

	c.consumer.RecordMetrics(ctx, len(msg.Value), time.Since(start), nil)
	c.consumer.EndSpan(span, nil)
}

// Close stops the consumer loop and releases the underlying reader. It is safe
// to call more than once and from multiple goroutines.
func (c *TopicConsumer) Close() error {
	c.closeOnce.Do(func() {
		close(c.done)
		c.closeErr = c.consumer.Close()
	})
	return c.closeErr
}

// isClosed reports whether Close has already been called.
func (c *TopicConsumer) isClosed() bool {
	select {
	case <-c.done:
		return true
	default:
		return false
	}
}

// firstPositive returns value when it is greater than zero, fallback otherwise.
func firstPositive(value, fallback int) int {
	if value > 0 {
		return value
	}
	return fallback
}

// firstPositiveDuration returns value when it is greater than zero, fallback
// otherwise.
func firstPositiveDuration(value, fallback time.Duration) time.Duration {
	if value > 0 {
		return value
	}
	return fallback
}
