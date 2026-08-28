package resource

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	otelresource "go.opentelemetry.io/otel/sdk/resource"
)

type Config struct {
	ServiceName      string
	ServiceVersion   string
	Environment      string
	ServiceNamespace string
}

func New(ctx context.Context, cfg Config) (*otelresource.Resource, error) {
	return otelresource.New(
		ctx,
		otelresource.WithFromEnv(),
		otelresource.WithTelemetrySDK(),
		otelresource.WithProcess(),
		otelresource.WithOS(),
		otelresource.WithContainer(),
		otelresource.WithHost(),
		otelresource.WithAttributes(
			attribute.String("service.name", cfg.ServiceName),
			attribute.String("service.version", cfg.ServiceVersion),
			attribute.String("deployment.environment.name", cfg.Environment),
			attribute.String("service.namespace", cfg.ServiceNamespace),
		),
	)
}
