package delivery

import (
	"context"
	"fmt"
	"log/slog"

	ingestionpb "github.com/vahidei/rcd-contracts/gen/go/api/ingestion_gateway/v1"
	sharedgrpc "github.com/vahidei/rcd-shared/go/grpc"
	"github.com/vahidei/rcd-shared/go/observability"
	"google.golang.org/grpc"
)

// Event is one item on its way to the ingestion gateway. Its fields are the ones
// the gateway request expects, so nothing has to be converted.
type Event struct {
	// SourceType carries the id of the driver that runs the source: the whole
	// downstream pipeline knows this value as source_type.
	SourceType string

	SourceKey    string
	SourceItemID string
	Timestamp    int64
	RawData      map[string]string
	Metadata     map[string]string
}

// EventSink is what the pipeline needs from the ingestion gateway: delivering
// one item at a time. The concrete GatewayClient satisfies it; a test swaps in
// a fake.
type EventSink interface {
	// Send delivers one item to the gateway.
	Send(ctx context.Context, event Event) error
}

// GatewayConfig holds what is needed to reach the ingestion gateway.
type GatewayConfig struct {
	Address string
}

// GatewayClient sends collected items to the ingestion gateway.
type GatewayClient struct {
	log    *slog.Logger
	client ingestionpb.IngestionServiceClient
	conn   *grpc.ClientConn
}

// NewGatewayClient connects to the ingestion gateway.
func NewGatewayClient(ctx context.Context, log *slog.Logger, obs *observability.Observability, cfg GatewayConfig) (*GatewayClient, error) {
	log = log.With("component", "gateway-client")

	log.InfoContext(ctx, "connecting to ingestion gateway", "address", cfg.Address)

	conn, err := sharedgrpc.NewClientConn(ctx, sharedgrpc.ClientConfig{
		Target:        cfg.Address,
		Observability: obs,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to connect to ingestion gateway: %w", err)
	}

	return &GatewayClient{
		log:    log,
		client: ingestionpb.NewIngestionServiceClient(conn),
		conn:   conn,
	}, nil
}

// Send delivers one item to the gateway.
func (c *GatewayClient) Send(ctx context.Context, event Event) error {
	_, err := c.client.IngestEvent(ctx, &ingestionpb.IngestRequest{
		SourceType:   event.SourceType,
		SourceKey:    event.SourceKey,
		SourceItemId: event.SourceItemID,
		Timestamp:    event.Timestamp,
		RawData:      event.RawData,
		Metadata:     event.Metadata,
	})
	if err != nil {
		return fmt.Errorf("failed to deliver the item %q: %w", event.SourceItemID, err)
	}

	return nil
}

// Close closes the connection to the gateway.
func (c *GatewayClient) Close() error {
	if c.conn == nil {
		return nil
	}

	return c.conn.Close()
}
