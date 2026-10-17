package delivery

import (
	"context"
	"fmt"
	"log/slog"

	datamonitoring "github.com/vahidei/rcd-contracts/gen/go/events/data_monitoring/v1"
	sharedKafka "github.com/vahidei/rcd-shared/go/kafka"
	"github.com/vahidei/rcd-shared/go/observability"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// MonitoringConfig holds what is needed to reach the monitoring topic.
type MonitoringConfig struct {
	Brokers          []string
	MonitoringTopic  string
	SecurityProtocol string
	SASLMechanism    string
	Username         string
	Password         string
}

// MonitoringPublisher sends the events that the data-monitoring service
// consumes: one event when data arrived and one on every health transition of
// a source.
//
// The publisher is deliberately dumb: it publishes what it is told. Throttling
// and the decision of when a source changed stay with the service that owns
// the source.
type MonitoringPublisher struct {
	log      *slog.Logger
	producer *sharedKafka.Producer
	brokers  []string
	topic    string
}

// NewMonitoringPublisher creates the monitoring publisher.
func NewMonitoringPublisher(
	log *slog.Logger,
	cfg MonitoringConfig,
	obs *observability.Observability,
) (*MonitoringPublisher, error) {
	producer, err := sharedKafka.NewProducer(sharedKafka.Config{
		SecurityProtocol: cfg.SecurityProtocol,
		SASLMechanism:    cfg.SASLMechanism,
		Username:         cfg.Username,
		Password:         cfg.Password,
	}, cfg.Brokers, obs)
	if err != nil {
		return nil, fmt.Errorf("failed to create the kafka producer: %w", err)
	}

	return &MonitoringPublisher{
		log:      log.With("component", "monitoring-publisher"),
		producer: producer,
		brokers:  cfg.Brokers,
		topic:    cfg.MonitoringTopic,
	}, nil
}

// DataReceived reports that data of one source arrived. sourceType is the id of
// the driver that runs the source, which is the value the downstream pipeline
// knows as source_type.
func (p *MonitoringPublisher) DataReceived(ctx context.Context, sourceType, sourceKey string) {
	p.publish(ctx, sourceKey, &datamonitoring.MonitoringEvent{
		MonitoringEventType: datamonitoring.MonitoringEventType_DATA_RECEIVED,
		SourceType:          sourceType,
		SourceKey:           sourceKey,
		OccurredAt:          timestamppb.Now(),
	})
}

// Health reports a health transition of one source. It is called when a run
// fails and when it works again, not on every single run.
func (p *MonitoringPublisher) Health(ctx context.Context, sourceType, sourceKey, errorCode string, healthy bool) {
	p.publish(ctx, sourceKey, &datamonitoring.MonitoringEvent{
		MonitoringEventType: datamonitoring.MonitoringEventType_HEALTH_CHECK,
		SourceType:          sourceType,
		SourceKey:           sourceKey,
		Healthy:             healthy,
		ErrorCode:           errorCode,
		OccurredAt:          timestamppb.Now(),
	})
}

// Close closes the kafka producer.
func (p *MonitoringPublisher) Close() error {
	if p.producer == nil {
		return nil
	}

	return p.producer.Close()
}

func (p *MonitoringPublisher) publish(ctx context.Context, sourceKey string, event *datamonitoring.MonitoringEvent) {
	payload, err := proto.Marshal(&datamonitoring.DataMonitoringEvent{
		Payload: &datamonitoring.DataMonitoringEvent_Monitoring{
			Monitoring: event,
		},
	})
	if err != nil {
		p.log.Error("failed to marshal the monitoring event", "error", err)

		return
	}

	if err := p.producer.Publish(ctx, p.topic, []byte(sourceKey), payload); err != nil {
		p.log.Error("failed to publish the monitoring event", "event", event.GetMonitoringEventType().String(), "error", err)
	}
}
