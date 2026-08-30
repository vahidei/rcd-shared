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

func NewProducer(cfg Config, obs *observability.Observability) (*Producer, error) {
	dialer, err := NewDialer(cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to create kafka dialer: %w", err)
	}

	writer := &segmentio.Writer{
		Balancer: &segmentio.LeastBytes{},
		Transport: &segmentio.Transport{
			Dial: dialer.DialFunc,
			TLS:  dialer.TLS,
			SASL: dialer.SASLMechanism,
		},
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

func (p *Producer) Publish(ctx context.Context, brokers []string, topic string, key, value []byte) error {
	p.writer.Addr = segmentio.TCP(brokers...)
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
