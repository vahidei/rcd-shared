package kafka

import (
	"context"
	"fmt"
	"time"

	segmentio "github.com/segmentio/kafka-go"
	"github.com/vahidei/rcd-shared/go/observability"
	obsKafka "github.com/vahidei/rcd-shared/go/observability/kafka"
	"go.opentelemetry.io/otel/trace"
)

// ConsumerConfig holds reader settings for shared creation.
type ConsumerConfig struct {
	Config
	Brokers        []string
	GroupID        string
	Topic          string
	MinBytes       int
	MaxBytes       int
	MaxWait        time.Duration
	CommitInterval time.Duration
}

// Consumer wraps segmentio/kafka-go Reader with OpenTelemetry tracing and metrics instrumentation.
type Consumer struct {
	reader  *segmentio.Reader
	obs     *observability.Observability
	metrics *consumerMetrics
	groupID string
	topic   string
}

// NewConsumer creates a new instrumented shared Kafka Consumer.
func NewConsumer(cfg ConsumerConfig, obs *observability.Observability) (*Consumer, error) {
	dialer, err := NewDialer(cfg.Config)
	if err != nil {
		return nil, fmt.Errorf("failed to create kafka dialer: %w", err)
	}

	reader := segmentio.NewReader(segmentio.ReaderConfig{
		Brokers:        cfg.Brokers,
		GroupID:        cfg.GroupID,
		Topic:          cfg.Topic,
		Dialer:         dialer,
		CommitInterval: cfg.CommitInterval,
		MinBytes:       cfg.MinBytes,
		MaxBytes:       cfg.MaxBytes,
		MaxWait:        cfg.MaxWait,
	})

	metrics, err := newConsumerMetrics(obs)
	if err != nil {
		return nil, err
	}

	return &Consumer{
		reader:  reader,
		obs:     obs,
		metrics: metrics,
		groupID: cfg.GroupID,
		topic:   cfg.Topic,
	}, nil
}

// FetchMessage reads a message from Kafka, extracts OpenTelemetry trace context, and starts a consumer span.
func (c *Consumer) FetchMessage(ctx context.Context) (segmentio.Message, context.Context, trace.Span, error) {
	msg, err := c.reader.FetchMessage(ctx)
	if err != nil {
		return segmentio.Message{}, ctx, nil, err
	}

	extractedCtx := ctx
	var span trace.Span

	if c.obs != nil {
		// 1. Adapter for reading headers from segmentio.Message
		carrier := obsKafka.Carrier{
			GetFunc: func(k string) string {
				for _, h := range msg.Headers {
					if h.Key == k {
						return string(h.Value)
					}
				}
				return ""
			},
			KeysFunc: func() []string {
				keys := make([]string, 0, len(msg.Headers))
				for _, h := range msg.Headers {
					keys = append(keys, h.Key)
				}
				return keys
			},
		}

		// 2. Extract context from message headers
		extractedCtx = obsKafka.Extract(ctx, c.obs.Propagator(), carrier)

		// 3. Start Consumer Span using extracted context
		extractedCtx, span = obsKafka.StartConsumer(extractedCtx, c.obs, msg.Topic, c.groupID)
	}

	return msg, extractedCtx, span, nil
}

// CommitMessages commits offsets for the specified messages.
func (c *Consumer) CommitMessages(ctx context.Context, msgs ...segmentio.Message) error {
	return c.reader.CommitMessages(ctx, msgs...)
}

// RecordMetrics records consumption time and size for metrics tracking.
func (c *Consumer) RecordMetrics(ctx context.Context, payloadSize int, duration time.Duration, err error) {
	c.metrics.record(ctx, c.topic, c.groupID, payloadSize, duration, err)
}

// EndSpan finishes the provided span and records error status if any.
func (c *Consumer) EndSpan(span trace.Span, err error) {
	if span != nil {
		obsKafka.EndSpan(span, err)
	}
}

// Close closes the underlying Kafka reader connection.
func (c *Consumer) Close() error {
	return c.reader.Close()
}
