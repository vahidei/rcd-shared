package grpc

import (
	"context"
	"fmt"
	"net"

	"github.com/vahidei/rcd-shared/go/observability"
	obsgrpc "github.com/vahidei/rcd-shared/go/observability/grpc"
	"google.golang.org/grpc"
)

type ServerConfig struct {
	Address       string
	Observability *observability.Observability
	Options       []grpc.ServerOption
}

type Server struct {
	*grpc.Server
	listener net.Listener
}

// NewServer builds a gRPC server configured with OpenTelemetry stats handler.
func NewServer(cfg ServerConfig) (*Server, error) {
	if cfg.Observability == nil {
		return nil, fmt.Errorf("observability instance is required")
	}

	lis, err := net.Listen("tcp", cfg.Address)
	if err != nil {
		return nil, fmt.Errorf("failed to listen on %s: %w", cfg.Address, err)
	}

	defaultOpts := obsgrpc.ServerOptions(cfg.Observability)
	opts := append(defaultOpts, cfg.Options...)

	grpcServer := grpc.NewServer(opts...)

	return &Server{
		Server:   grpcServer,
		listener: lis,
	}, nil
}

// Start listens and serves incoming gRPC connections.
func (s *Server) Start() error {
	return s.Serve(s.listener)
}

// Addr returns the server's network listener address.
func (s *Server) Addr() net.Addr {
	return s.listener.Addr()
}

func (s *Server) GracefulStopContext(ctx context.Context) error {
	if ctx == nil {
		return fmt.Errorf("shutdown context cannot be nil")
	}

	stopped := make(chan struct{})

	go func() {
		s.GracefulStop()
		close(stopped)
	}()

	select {
	case <-stopped:
		return nil

	case <-ctx.Done():
		s.Stop()
		return ctx.Err()
	}
}
