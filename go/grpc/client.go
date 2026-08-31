package grpc

import (
	"context"
	"fmt"

	"github.com/vahidei/rcd-shared/go/observability"
	obsgrpc "github.com/vahidei/rcd-shared/go/observability/grpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type ClientConfig struct {
	Target        string
	Observability *observability.Observability
	Options       []grpc.DialOption
}

// NewClientConn establishes a new gRPC client connection using the updated grpc.NewClient API.
func NewClientConn(ctx context.Context, cfg ClientConfig) (*grpc.ClientConn, error) {
	if cfg.Observability == nil {
		return nil, fmt.Errorf("observability instance is required")
	}

	defaultOpts := []grpc.DialOption{
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	}

	defaultOpts = append(defaultOpts, obsgrpc.ClientOptions(cfg.Observability)...)
	opts := append(defaultOpts, cfg.Options...)

	conn, err := grpc.NewClient(cfg.Target, opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to create grpc client for target %s: %w", cfg.Target, err)
	}

	return conn, nil
}
