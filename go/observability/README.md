# platform-observability

Shared OpenTelemetry SDK for Go microservices.

## Public API

```go
telemetry, err := observability.NewFromEnv(ctx)
if err != nil {
    return err
}
defer telemetry.Shutdown(ctx)
```

Use:

```go
telemetry.Tracer("orders")
telemetry.Meter("orders")
telemetry.Logger()
telemetry.Propagator()
```

gRPC:

```go
server := grpc.NewServer(obsgrpc.ServerOptions(telemetry)...)
conn, err := grpc.NewClient(target, obsgrpc.ClientOptions(telemetry)...)
```

Kafka propagation is client-neutral. Adapt your Kafka library's headers to `kafka.Carrier`, then call `kafka.Inject` on producer and `kafka.Extract` before starting a consumer span.

## Environment

Required:

- `OTEL_SERVICE_NAME`

Usually set by Kustomize:

- `OTEL_SERVICE_VERSION`
- `OTEL_DEPLOYMENT_ENVIRONMENT`
- `OTEL_SERVICE_NAMESPACE`
- `OTEL_EXPORTER_OTLP_ENDPOINT`
- `OTEL_EXPORTER_OTLP_INSECURE`
- `OTEL_TRACE_SAMPLE_RATIO`

Optional:

- `OTEL_BSP_SCHEDULE_DELAY` in milliseconds
- `OTEL_METRIC_EXPORT_INTERVAL` in milliseconds
- `OTEL_EXPORTER_OTLP_HEADERS` as `key=value,key2=value2`

## Design rules

The public package exposes application-facing APIs only. OpenTelemetry SDK/provider/exporter implementation details live under `internal/` and cannot be imported by consuming services.

The package does not install OpenTelemetry global providers. Provider lifecycle is owned by the returned `Observability` object.

Kubernetes infrastructure is outside this package. Collector/Tempo/Loki/Mimir/Grafana are expected to be installed separately, typically with Helm. Per-service environment configuration can be managed with Kustomize.
