package observability

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel/log"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	internalexporters "github.com/vahidei/rcd-shared/go/observability/internal/exporters"
	internalproviders "github.com/vahidei/rcd-shared/go/observability/internal/providers"
	internalresource "github.com/vahidei/rcd-shared/go/observability/internal/resource"
)

type Observability struct {
	providers    *internalproviders.Set
	propagator   propagation.TextMapPropagator
	logger       *slog.Logger
	shutdownOnce sync.Once
	shutdownErr  error
}

func New(ctx context.Context, cfg Config) (*Observability, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	res, err := internalresource.New(ctx, internalresource.Config{
		ServiceName:      cfg.ServiceName,
		ServiceVersion:   cfg.ServiceVersion,
		Environment:      cfg.Environment,
		ServiceNamespace: cfg.ServiceNamespace,
	})
	if err != nil {
		return nil, fmt.Errorf("create resource: %w", err)
	}

	exps, err := internalexporters.New(ctx, internalexporters.Config{
		Endpoint: cfg.OTLPEndpoint,
		Insecure: cfg.OTLPInsecure,
		Headers:  cfg.OTLPHeaders,
	})
	if err != nil {
		return nil, err
	}

	providers, err := internalproviders.New(ctx, internalproviders.Config{
		TraceExporter:  exps.Traces,
		MetricExporter: exps.Metrics,
		LogExporter:    exps.Logs,
		Resource:       res,
		SampleRatio:    cfg.TraceSampleRatio,
		BatchTimeout:   cfg.BatchTimeout,
		MetricInterval: cfg.MetricInterval,
	})
	if err != nil {
		_ = exps.Traces.Shutdown(ctx)
		_ = exps.Metrics.Shutdown(ctx)
		_ = exps.Logs.Shutdown(ctx)
		return nil, err
	}

	propagator := propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	)

	logger := otelslog.NewLogger(
		cfg.ServiceName,
		otelslog.WithLoggerProvider(providers.Logger),
	)

	return &Observability{providers: providers, propagator: propagator, logger: logger}, nil
}

func NewFromEnv(ctx context.Context) (*Observability, error) {
	cfg, err := ConfigFromEnv()
	if err != nil {
		return nil, err
	}
	return New(ctx, cfg)
}

func (o *Observability) Tracer(name string, opts ...trace.TracerOption) trace.Tracer {
	return o.providers.Tracer.Tracer(name, opts...)
}

func (o *Observability) Meter(name string, opts ...metric.MeterOption) metric.Meter {
	return o.providers.Meter.Meter(name, opts...)
}

func (o *Observability) Logger() *slog.Logger                      { return o.logger }
func (o *Observability) Propagator() propagation.TextMapPropagator { return o.propagator }
func (o *Observability) TracerProvider() trace.TracerProvider      { return o.providers.Tracer }
func (o *Observability) MeterProvider() metric.MeterProvider       { return o.providers.Meter }
func (o *Observability) LoggerProvider() log.LoggerProvider        { return o.providers.Logger }

func (o *Observability) Shutdown(ctx context.Context) error {
	o.shutdownOnce.Do(func() { o.shutdownErr = internalproviders.Shutdown(ctx, o.providers) })
	return o.shutdownErr
}
