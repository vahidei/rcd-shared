package providers

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdkresource "go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

type Config struct {
	TraceExporter  *otlptracegrpc.Exporter
	MetricExporter *otlpmetricgrpc.Exporter
	LogExporter    *otlploggrpc.Exporter
	Resource       *sdkresource.Resource
	SampleRatio    float64
	BatchTimeout   time.Duration
	MetricInterval time.Duration
}

type Set struct {
	Tracer *sdktrace.TracerProvider
	Meter  *sdkmetric.MeterProvider
	Logger *sdklog.LoggerProvider
}

func New(_ context.Context, cfg Config) (*Set, error) {
	if cfg.TraceExporter == nil || cfg.MetricExporter == nil || cfg.LogExporter == nil {
		return nil, errors.New("all telemetry exporters are required")
	}

	tracer := sdktrace.NewTracerProvider(
		sdktrace.WithResource(cfg.Resource),
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(cfg.SampleRatio))),
		sdktrace.WithBatcher(cfg.TraceExporter, sdktrace.WithBatchTimeout(cfg.BatchTimeout)),
	)

	meter := sdkmetric.NewMeterProvider(
		sdkmetric.WithResource(cfg.Resource),
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(cfg.MetricExporter, sdkmetric.WithInterval(cfg.MetricInterval))),
	)

	logger := sdklog.NewLoggerProvider(
		sdklog.WithResource(cfg.Resource),
		sdklog.WithProcessor(sdklog.NewBatchProcessor(cfg.LogExporter)),
	)

	return &Set{Tracer: tracer, Meter: meter, Logger: logger}, nil
}

func Shutdown(ctx context.Context, set *Set) error {
	if set == nil {
		return nil
	}
	var errs []error
	if set.Logger != nil {
		if err := set.Logger.Shutdown(ctx); err != nil {
			errs = append(errs, fmt.Errorf("logger: %w", err))
		}
	}
	if set.Meter != nil {
		if err := set.Meter.Shutdown(ctx); err != nil {
			errs = append(errs, fmt.Errorf("meter: %w", err))
		}
	}
	if set.Tracer != nil {
		if err := set.Tracer.Shutdown(ctx); err != nil {
			errs = append(errs, fmt.Errorf("tracer: %w", err))
		}
	}
	return errors.Join(errs...)
}
