package data_monitoring_event_publisher

import (
	"context"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/segmentio/kafka-go"

	pb "github.com/vahidei/rcd-contracts/gen/go/events/data_monitoring/v1"
)

// Publisher defines the interface for publishing data monitoring events.
type Publisher interface {
	PublishHealthCheck(ctx context.Context, event HealthCheckEvent) error
	PublishDataReceived(ctx context.Context, event DataReceivedEvent) error
	PublishDataDelivered(ctx context.Context, event DataDeliveredEvent) error
	PublishDataDeliveryFailed(ctx context.Context, event DataDeliveryFailedEvent) error
}

// kafkaPublisher is an implementation of the Publisher interface that publishes events to Kafka.
type kafkaPublisher struct {
	writer *kafka.Writer
}

// New creates a new instance of a Kafka-based event publisher.
// The caller is responsible for creating and managing the kafka.Writer,
// including closing it when it's no longer needed.
func New(writer *kafka.Writer) Publisher {
	return &kafkaPublisher{writer: writer}
}

// HealthCheckEvent represents the data for a health check event.
type HealthCheckEvent struct {
	SourceType string
	SourceKey  string
	Healthy    bool
	ErrorCode  *string
	OccurredAt time.Time
}

// DataReceivedEvent represents the data for a data received event.
type DataReceivedEvent struct {
	SourceType string
	SourceKey  string
	OccurredAt time.Time
}

// DataDeliveredEvent represents the data for a data delivered event.
type DataDeliveredEvent struct {
	CastID         uint64
	SubscriptionID uint64
	OccurredAt     time.Time
}

// DataDeliveryFailedEvent represents the data for a data delivery failed event.
type DataDeliveryFailedEvent struct {
	CastID         uint64
	SubscriptionID uint64
	ErrorCode      string
	OccurredAt     time.Time
}

func (p *kafkaPublisher) PublishHealthCheck(ctx context.Context, event HealthCheckEvent) error {
	var errorCode string
	if event.ErrorCode != nil {
		errorCode = *event.ErrorCode
	}
	protoEvent := &pb.MonitoringEvent{
		EventType:  pb.EventType_HEALTH_CHECK,
		SourceType: event.SourceType,
		SourceKey:  event.SourceKey,
		Healthy:    event.Healthy,
		ErrorCode:  errorCode,
		OccurredAt: toTimestamp(event.OccurredAt),
	}
	return p.publish(ctx, protoEvent)
}

func (p *kafkaPublisher) PublishDataReceived(ctx context.Context, event DataReceivedEvent) error {
	protoEvent := &pb.MonitoringEvent{
		EventType:  pb.EventType_DATA_RECEIVED,
		SourceType: event.SourceType,
		SourceKey:  event.SourceKey,
		OccurredAt: toTimestamp(event.OccurredAt),
	}
	return p.publish(ctx, protoEvent)
}

func (p *kafkaPublisher) PublishDataDelivered(ctx context.Context, event DataDeliveredEvent) error {
	protoEvent := &pb.MonitoringEvent{
		EventType:      pb.EventType_DATA_DELIVERED,
		CastId:         event.CastID,
		SubscriptionId: event.SubscriptionID,
		OccurredAt:     toTimestamp(event.OccurredAt),
	}
	return p.publish(ctx, protoEvent)
}

func (p *kafkaPublisher) PublishDataDeliveryFailed(ctx context.Context, event DataDeliveryFailedEvent) error {
	protoEvent := &pb.MonitoringEvent{
		EventType:      pb.EventType_DATA_DELIVERY_FAILED,
		CastId:         event.CastID,
		SubscriptionId: event.SubscriptionID,
		ErrorCode:      event.ErrorCode,
		OccurredAt:     toTimestamp(event.OccurredAt),
	}
	return p.publish(ctx, protoEvent)
}

// publish serializes the protobuf event and sends it to Kafka.
func (p *kafkaPublisher) publish(ctx context.Context, event *pb.MonitoringEvent) error {
	msgBytes, err := proto.Marshal(event)
	if err != nil {
		return err
	}

	msg := kafka.Message{
		Value: msgBytes,
	}

	return p.writer.WriteMessages(ctx, msg)
}

func toTimestamp(v any) *timestamppb.Timestamp {
	switch v := v.(type) {
	case time.Time:
		return timestamppb.New(v)
	case *timestamppb.Timestamp:
		return v
	default:
		return nil
	}
}
