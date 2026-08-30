package kafka

import (
	"context"
	"fmt"
	"time"

	"github.com/vahidei/rcd-shared/go/observability"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

type producerMetrics struct {
	publishCounter metric.Int64Counter
	publishBytes   metric.Int64Counter
	publishLatency metric.Float64Histogram
}

func newProducerMetrics(obs *observability.Observability) (*producerMetrics, error) {
	if obs == nil {
		return nil, nil
	}

	meter := obs.Meter("github.com/vahidei/rcd-shared/go/kafka")

	publishCounter, err := meter.Int64Counter(
		"messaging_kafka_producer_messages_total",
		metric.WithDescription("Total number of messages sent to Kafka"),
		metric.WithUnit("{message}"),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create publishCounter metric: %w", err)
	}

	publishBytes, err := meter.Int64Counter(
		"messaging_kafka_producer_bytes_total",
		metric.WithDescription("Total number of bytes sent to Kafka"),
		metric.WithUnit("By"),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create publishBytes metric: %w", err)
	}

	publishLatency, err := meter.Float64Histogram(
		"messaging_kafka_producer_duration_seconds",
		metric.WithDescription("Duration of Kafka write operations in seconds"),
		metric.WithUnit("s"),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create publishLatency metric: %w", err)
	}

	return &producerMetrics{
		publishCounter: publishCounter,
		publishBytes:   publishBytes,
		publishLatency: publishLatency,
	}, nil
}

func (m *producerMetrics) record(ctx context.Context, topic string, payloadSize int, duration time.Duration, err error) {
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
		attribute.String("status", status),
	)

	m.publishCounter.Add(ctx, 1, attrs)
	m.publishBytes.Add(ctx, int64(payloadSize), attrs)
	m.publishLatency.Record(ctx, duration.Seconds(), attrs)
}
