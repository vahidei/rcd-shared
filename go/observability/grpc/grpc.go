package grpc

import (
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"

	"github.com/vahidei/rcd-shared/go/observability"
)

func ServerOptions(obs *observability.Observability) []grpc.ServerOption {
	return []grpc.ServerOption{
		grpc.StatsHandler(otelgrpc.NewServerHandler(
			otelgrpc.WithTracerProvider(obs.TracerProvider()),
			otelgrpc.WithMeterProvider(obs.MeterProvider()),
			otelgrpc.WithPropagators(obs.Propagator()),
		)),
	}
}

func ClientOptions(obs *observability.Observability) []grpc.DialOption {
	return []grpc.DialOption{
		grpc.WithStatsHandler(otelgrpc.NewClientHandler(
			otelgrpc.WithTracerProvider(obs.TracerProvider()),
			otelgrpc.WithMeterProvider(obs.MeterProvider()),
			otelgrpc.WithPropagators(obs.Propagator()),
		)),
	}
}
