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

type Producer struct {
	writer  *segmentio.Writer
	obs     *observability.Observability
	metrics *producerMetrics
}

func NewProducer(cfg Config, brokers []string, obs *observability.Observability) (*Producer, error) {
	dialer, err := NewDialer(cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to create kafka dialer: %w", err)
	}

	if len(brokers) == 0 {
		return nil, fmt.Errorf("kafka brokers must not be empty")
	}

	writer := &segmentio.Writer{
		Addr:     segmentio.TCP(brokers...),
		Balancer: &segmentio.LeastBytes{},
		Transport: &segmentio.Transport{
			Dial: dialer.DialFunc,
			TLS:  dialer.TLS,
			SASL: dialer.SASLMechanism,
		},
	}

	// Override batching defaults only when explicitly configured.
	if cfg.BatchTimeout > 0 {
		writer.BatchTimeout = cfg.BatchTimeout
	}

	if cfg.BatchSize > 0 {
		writer.BatchSize = cfg.BatchSize
	}

	metrics, err := newProducerMetrics(obs)
	if err != nil {
		return nil, err
	}

	return &Producer{
		writer:  writer,
		obs:     obs,
		metrics: metrics,
	}, nil
}

func (p *Producer) Publish(ctx context.Context, topic string, key, value []byte) error {
	startTime := time.Now()

	msg := segmentio.Message{
		Topic: topic,
		Key:   key,
		Value: value,
	}

	var err error
	if p.obs != nil {
		var span trace.Span
		ctx, span = obsKafka.StartProducer(ctx, p.obs, topic)
		defer func() {
			obsKafka.EndSpan(span, err)
		}()

		carrier := obsKafka.Carrier{
			SetFunc: func(k, v string) {
				msg.Headers = append(msg.Headers, segmentio.Header{
					Key:   k,
					Value: []byte(v),
				})
			},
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

		obsKafka.Inject(ctx, p.obs.Propagator(), carrier)
	}

	err = p.writer.WriteMessages(ctx, msg)

	p.metrics.record(ctx, topic, len(key)+len(value), time.Since(startTime), err)

	return err
}

func (p *Producer) Close() error {
	return p.writer.Close()
}
