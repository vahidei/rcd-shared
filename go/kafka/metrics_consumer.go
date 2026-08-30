package kafka

import (
	"context"
	"fmt"
	"time"

	"github.com/vahidei/rcd-shared/go/observability"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

type consumerMetrics struct {
	consumeCounter metric.Int64Counter
	consumeBytes   metric.Int64Counter
	consumeLatency metric.Float64Histogram
}

func newConsumerMetrics(obs *observability.Observability) (*consumerMetrics, error) {
	if obs == nil {
		return nil, nil
	}

	meter := obs.Meter("github.com/vahidei/rcd-shared/go/kafka")

	consumeCounter, err := meter.Int64Counter(
		"messaging_kafka_consumer_messages_total",
		metric.WithDescription("Total number of messages consumed from Kafka"),
		metric.WithUnit("{message}"),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create consumeCounter metric: %w", err)
	}

	consumeBytes, err := meter.Int64Counter(
		"messaging_kafka_consumer_bytes_total",
		metric.WithDescription("Total number of bytes consumed from Kafka"),
		metric.WithUnit("By"),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create consumeBytes metric: %w", err)
	}

	consumeLatency, err := meter.Float64Histogram(
		"messaging_kafka_consumer_duration_seconds",
		metric.WithDescription("Duration of Kafka read/process operations in seconds"),
		metric.WithUnit("s"),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create consumeLatency metric: %w", err)
	}

	return &consumerMetrics{
		consumeCounter: consumeCounter,
		consumeBytes:   consumeBytes,
		consumeLatency: consumeLatency,
	}, nil
}

func (m *consumerMetrics) record(ctx context.Context, topic, groupID string, payloadSize int, duration time.Duration, err error) {
	if m == nil {
		return
	}

	status := "success"
	if err != nil {
		status = "error"
	}

	attrs := metric.WithAttributes(
		attribute.String("messaging.system", "kafka"),
		attribute.String("messaging.destination.name", topic),
		attribute.String("messaging.consumer.group.name", groupID),
		attribute.String("status", status),
	)

	m.consumeCounter.Add(ctx, 1, attrs)
	m.consumeBytes.Add(ctx, int64(payloadSize), attrs)
	m.consumeLatency.Record(ctx, duration.Seconds(), attrs)
}
