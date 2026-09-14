# observability-core

Shared OpenTelemetry SDK for TypeScript microservices — the TypeScript mirror of
[`go/observability`](../../go/observability). Lets TypeScript/NestJS services join
the platform-wide trace / log / metric stream with the same environment contract.

## Public API

```ts
import { newObservabilityFromEnv } from '@vahidei/observability-core'

const telemetry = newObservabilityFromEnv()
```

Use:

```ts
telemetry.tracer('orders')
telemetry.meter('orders')
telemetry.logger()
telemetry.propagator()
```

On shutdown:

```ts
await telemetry.shutdown()
```

### NestJS

Use [`@vahidei/observability-nestjs`](../observability-nestjs) for request-level
spans (HTTP/gRPC) and NestJS-aware logging.

## Sub-path exports (mirrors Go package layout)

- `@vahidei/observability-core/kafka` — client-neutral Kafka propagation and
  `messaging.*` span helpers (like `go/observability/kafka`).
- `@vahidei/observability-core/testutil` — `MapCarrier` test helper.
- `@vahidei/observability-core/propagation` — W3C propagator and carrier helpers.
- `@vahidei/observability-core/logger` — OTel log appender.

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

Same variables as the Go package, so the same Kustomize patch can be shared.

## Design rules (mirrors Go)

- Public surface exposes application-facing APIs only. SDK/provider/exporter
  implementation lives under `src/internal` and is not exported.
- The package does **not** install global providers — provider lifecycle is owned
  by the returned `Observability` object (call `shutdown()`).
- The only global installed (opt-in via `registerContextManager()`, and by
  default from the NestJS adapter) is the async-hooks **context manager**, which
  `@opentelemetry/api` needs to propagate trace context across `await` in
  requests. Without it, `@opentelemetry/api` uses a no-op context manager.
- Later, set `OTEL_EXPORTER_OTLP_ENDPOINT` to your collector gateway; the default
  matches the Go default (`otel-gateway.observability.svc.cluster.local:4317`,
  gRPC).

## Development

```sh
npm install
npm test
```