package delivery

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	deduppb "github.com/vahidei/rcd-contracts/gen/go/api/dedup/v1"
	sharedgrpc "github.com/vahidei/rcd-shared/go/grpc"
	"github.com/vahidei/rcd-shared/go/observability"
	"google.golang.org/grpc"
)

// Identity is one key to check. The subject scopes it (for the collector that
// is the source_key, the globally unique key of the source) and the key is the
// id of the item: a batch may mix subjects, so the scope travels with the key.
type Identity struct {
	Subject string
	Key     string
}

// KeyResult is the verdict of one identity of an Accept call.
type KeyResult struct {
	Subject string
	Key     string

	// Accepted is true when this call registered the key: the item is new and
	// may be sent. False means the key was already known: the item is a
	// duplicate and must be dropped.
	Accepted bool
}

// DedupService is what the pipeline needs from a dedup service. The concrete
// DedupClient satisfies it; a test swaps in a fake.
type DedupService interface {
	// Accept registers the identities that are missing and reports one
	// verdict per identity, in request order.
	Accept(ctx context.Context, requestID string, identities []Identity) ([]KeyResult, error)

	// Release undoes a previous Accept so an item whose delivery failed
	// afterwards can be retried instead of being dropped as a duplicate later.
	Release(ctx context.Context, identities []Identity) (int, error)
}

// DedupConfig holds what is needed to reach the dedup service.
type DedupConfig struct {
	Address string

	// Timeout bounds one Accept/Release call, so a stalled dedup service fails
	// a run instead of holding it forever.
	Timeout time.Duration
}

// DedupClient talks to the dedup microservice: before anything is delivered,
// the collector asks it whether the identities of a batch are new, and the
// service registers the new ones atomically. That check is the only thing that
// makes the answer safe across collector pods — the local buffer of a pod
// never sees what another pod already accepted.
type DedupClient struct {
	log     *slog.Logger
	timeout time.Duration
	client  deduppb.DedupServiceClient
	conn    *grpc.ClientConn
}

// NewDedupClient connects to the dedup service.
func NewDedupClient(ctx context.Context, log *slog.Logger, obs *observability.Observability, cfg DedupConfig) (*DedupClient, error) {
	log = log.With("component", "dedup-client")

	log.InfoContext(ctx, "connecting to dedup service", "address", cfg.Address)

	conn, err := sharedgrpc.NewClientConn(ctx, sharedgrpc.ClientConfig{
		Target:        cfg.Address,
		Observability: obs,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to connect to the dedup service: %w", err)
	}

	return &DedupClient{
		log:     log,
		timeout: cfg.Timeout,
		client:  deduppb.NewDedupServiceClient(conn),
		conn:    conn,
	}, nil
}

// Close closes the connection to the dedup service.
func (c *DedupClient) Close() error {
	if c.conn == nil {
		return nil
	}

	return c.conn.Close()
}

// Accept registers the identities that are missing and reports one verdict per
// identity, in request order.
//
// requestID identifies the batch and must stay the same for every retry of
// that exact batch: the service stores the verdicts of the first execution and
// returns them unchanged for a repeat, so a reply that is lost on the way can
// never turn an accepted item into a duplicate.
func (c *DedupClient) Accept(ctx context.Context, requestID string, identities []Identity) ([]KeyResult, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	response, err := c.client.Accept(ctx, &deduppb.AcceptRequest{
		RequestId:  requestID,
		Identities: toProtoIdentities(identities),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to accept %d identities of request %q: %w", len(identities), requestID, err)
	}

	results := make([]KeyResult, 0, len(response.GetResults()))
	for _, result := range response.GetResults() {
		results = append(results, KeyResult{
			Subject:  result.GetSubject(),
			Key:      result.GetKey(),
			Accepted: result.GetAccepted(),
		})
	}

	return results, nil
}

// Release undoes a previous Accept so an item whose delivery failed afterwards
// can be retried instead of being dropped as a duplicate later.
func (c *DedupClient) Release(ctx context.Context, identities []Identity) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	response, err := c.client.Release(ctx, &deduppb.ReleaseRequest{
		Identities: toProtoIdentities(identities),
	})
	if err != nil {
		return 0, fmt.Errorf("failed to release %d identities: %w", len(identities), err)
	}

	return int(response.GetReleased()), nil
}

// toProtoIdentities converts the local view of a batch into the contract.
func toProtoIdentities(identities []Identity) []*deduppb.Identity {
	proto := make([]*deduppb.Identity, 0, len(identities))
	for _, identity := range identities {
		proto = append(proto, &deduppb.Identity{
			Subject: identity.Subject,
			Key:     identity.Key,
		})
	}

	return proto
}
