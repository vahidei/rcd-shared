package http

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync/atomic"
)

type Config struct {
	Port string
}

type Server struct {
	log      *slog.Logger
	server   *http.Server
	mux      *http.ServeMux
	isReady  atomic.Bool
	listener net.Listener
}

// NewServer initializes a shared HTTP server with built-in health and readiness endpoints.
func NewServer(log *slog.Logger, cfg Config) *Server {
	mux := http.NewServeMux()
	log = log.With("component", "shared-http-server")

	s := &Server{
		log: log,
		mux: mux,
		server: &http.Server{
			Addr:    cfg.Port,
			Handler: mux,
		},
	}

	// Register default health and readiness routes
	s.registerDefaultRoutes()

	return s
}

// registerDefaultRoutes registers health and readiness probes.
func (s *Server) registerDefaultRoutes() {
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("OK"))
	})

	s.mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if s.isReady.Load() {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("READY"))
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("NOT READY"))
	})
}

// RegisterRoute allows specific microservices to attach custom HTTP handlers.
func (s *Server) RegisterRoute(pattern string, handler http.HandlerFunc) {
	s.mux.HandleFunc(pattern, handler)
}

// RegisterHandler allows attaching standard http.Handler (e.g., custom routers like Chi or Gin).
func (s *Server) RegisterHandler(pattern string, handler http.Handler) {
	s.mux.Handle(pattern, handler)
}

// SetReady updates the readiness status to true.
func (s *Server) SetReady() {
	s.isReady.Store(true)
	s.log.Info("server state set to ready")
}

// SetNotReady updates the readiness status to false.
func (s *Server) SetNotReady() {
	s.isReady.Store(false)
	s.log.Info("server state set to not ready")
}

// Start launches the HTTP server.
func (s *Server) Start() error {
	lis, err := net.Listen("tcp", s.server.Addr)
	if err != nil {
		return fmt.Errorf("failed to listen on %s: %w", s.server.Addr, err)
	}
	s.listener = lis

	s.log.InfoContext(context.Background(), "starting HTTP server", "address", lis.Addr().String())
	return s.server.Serve(lis)
}

// Shutdown gracefully stops the HTTP server.
func (s *Server) Shutdown(ctx context.Context) error {
	s.log.InfoContext(ctx, "stopping HTTP server")
	return s.server.Shutdown(ctx)
}
