# observability-nestjs

NestJS adapter that connects [`@vahidei/observability-core`](../observability-core)
to NestJS applications so TypeScript microservices join the platform-wide
trace / log / metric stream (alongside the Go services using
`go/observability`).

## Usage

```ts
// main.ts — NestJS app entry
import 'reflect-metadata'
import { NestFactory } from '@nestjs/core'
import { Module } from '@nestjs/common'
import { ObservabilityModule } from '@vahidei/observability-nestjs'

@Module({ imports: [ObservabilityModule.forRoot()] })
class AppModule {}

async function bootstrap() {
  const app = await NestFactory.create(AppModule)
  await app.listen(3000)
}
bootstrap()
```

`ObservabilityModule.forRoot()`:

- creates the core `Observability` from the `OTEL_*` env vars (same variables as
  `go/observability` and `@vahidei/observability-core`),
- registers the async-hooks context manager + global providers so that
  OTel API instrumentations work (`registerGlobal: false` to disable),
- installs a **global HTTP interceptor** that extracts `traceparent`/`baggage`
  from request headers, creates a SERVER span per request (`http.*`
  attributes), and runs the handler within the span scope,
- provides `ObservabilityService` and calls `shutdown()` on app shutdown.

## What you get

| Concern      | Where |
| ------------ | ----- |
| Trace        | `service.tracer(name)` / global `trace.getTracer` via core |
| HTTP spans   | `ObservabilityHttpInterceptor` (registered globally) |
| gRPC spans   | `grpcServerInterceptors(obs)` / `grpcClientInterceptors(obs)` (see below) |
| Kafka        | client-neutral `kafka` sub-path of the core package |
| Logs         | `ObservabilityLoggerService` (Nest `LoggerService`) |
| Metrics      | `service.meter(name)` / global `metrics.getMeter` via core |
| Propagation  | W3C `traceparent`/`baggage` via core propagator |

### Logging

```ts
import { NestFactory } from '@nestjs/core'
import { ObservabilityLoggerService } from '@vahidei/observability-nestjs'

// either swap the Nest logger ...
const app = await NestFactory.create(AppModule, {
  logger: false,
})
app.useLogger(new ObservabilityLoggerService(service))
// or register it as an APP_FILTER provider so every Logger call is captured
```

Log records get `trace_id` / `span_id` from the active span automatically and
`service.name` from the Resource.

### gRPC

`grpcServerInterceptors(obs)` and `grpcClientInterceptors(obs)` return
`@grpc/grpc-js` interceptor arrays (SERVER/CLIENT spans, metadata
`inject`/`extract`). Pass them to the `interceptors` option of your grpc-js
`Server`/`Client` (which is the transport underneath `@nestjs/microservices`
GRPC):

```ts
import { grpcServerInterceptors } from '@vahidei/observability-nestjs'

serverOptions = {
  ...,
  interceptors: grpcServerInterceptors(service.telemetry),
}
```

### Kafka

Instrumentation stays client-neutral in the core package
(`@vahidei/observability-core/kafka`) — **no Kafka client is replaced**. The
standard NestJS `ClientsModule.registerAsync([...])` / `Transport.KAFKA` setup
keeps working as-is; you only layer two small things on your existing code.

#### Producer — standard `ClientKafka` (no approach change)

Your `emit('topic', payload)` calls keep working, but the payload must be
wrapped as `{ value: payload, headers }` so NestJS's `KafkaRequestSerializer`
forwards the headers to the broker (the serializer only passes `headers`
through when the emitted object contains `value` or `key`):

```ts
import { context } from '@opentelemetry/api'
import { firstValueFrom } from 'rxjs'
import { kafka } from '@vahidei/observability-core/kafka'
import { kafkaHeadersCarrier } from '@vahidei/observability-nestjs'

async publishOrder(payload: unknown) {
  const telemetry = this.obs.telemetry
  const topic = 'orders.created'

  const started = kafka.startProducer(context.active(), telemetry, topic)
  const headers: Record<string, string> = {}
  kafka.inject(started.ctx, kafkaHeadersCarrier(headers), telemetry.propagator())

  try {
    await firstValueFrom(this.client.emit(topic, { value: payload, headers }))
  } catch (e) {
    kafka.endSpan(started.span, e)
    throw e
  }
  kafka.endSpan(started.span)
}
```

**Even less invasive:** `wrapKafkaClient(client, () => obs.telemetry)` from this
package wraps your standard `ClientKafka` so `emit`/`send` automatically start
the PRODUCER span, inject the trace headers and wrap the payload — call sites
stay 100% unchanged. If you already emit a `KafkaMessage` shape
(`{ key, value, headers }`), wrapKafkaClient **merges** the trace headers into
your existing `headers` (so other headers like `idempotency-key` are kept) and
leaves `key` / `value` untouched:

```ts
// provider registration (replaces ClientsModule.registerAsync for the client,
// using the same Transport.KAFKA options):
{
  provide: 'KAFKA_SERVICE',
  inject: [ConfigService, ObservabilityService],
  useFactory: (config: ConfigService, obs: ObservabilityService) => {
    const client = ClientProxyFactory.create({
      transport: Transport.KAFKA,
      options: {
        // همان client / consumer / ssl / sasl / retry های قبلی شما
        client: { clientId: 'rcd-api', brokers: config.get('kafka.brokers') },
        consumer: { groupId: config.get('kafka.groupId') },
      },
    })
    return wrapKafkaClient(client, () => obs.telemetry)
  },
}

// call sites unchanged:
await firstValueFrom(this.client.emit('orders.created', { orderId: 1 }))
```

(`kafkaHeadersCarrier(headers)` reads and writes the same headers object, so
the injected `traceparent`/`baggage` keys land on the wire.)

#### Consumer — `@MessagePattern` (no approach change)

```ts
import { context } from '@opentelemetry/api'
import { Controller } from '@nestjs/common'
import { Ctx, KafkaContext, MessagePattern, Payload } from '@nestjs/microservices'
import { kafka } from '@vahidei/observability-core/kafka'
import { kafkaHeadersCarrier, ObservabilityService } from '@vahidei/observability-nestjs'

@Controller()
export class OrdersConsumer {
  constructor(private readonly obs: ObservabilityService) {}

  @MessagePattern('orders.created')
  async handle(@Payload() payload: unknown, @Ctx() kafkaCtx: KafkaContext) {
    const telemetry = this.obs.telemetry
    const message = kafkaCtx.getMessage()

    // 1. extract the trace from the incoming headers
    const parent = kafka.extract(
      context.active(),
      kafkaHeadersCarrier(message.headers),
      telemetry.propagator(),
    )
    // 2. CONSUMER span before processing (matches go/observability/kafka)
    const started = kafka.startConsumer(parent, telemetry, message.topic, 'orders-consumer')

    let error: unknown
    try {
      // 3. process inside the span so child spans / log records link up
      return await context.with(started.ctx, async () => {
        this.obs.logger().info('processing order', { 'order.id': payload['id'] })
        // ...business logic...
        return 'OK'
      })
    } catch (err) {
      error = err
      throw err
    } finally {
      kafka.endSpan(started.span, error)
    }
  }
}
```

Header names written/read are `traceparent`, `tracestate` and `baggage` — the
same W3C keys the Go side injects, so Go ↔ TypeScript services share one trace
through Kafka too. If you use a plain `kafkajs` producer instead of
`ClientKafka`, pass the same `headers` object to `producer.send(...)`.

Low-level metadata helpers are also exported (`injectMetadata`,
`extractMetadata`) for custom transports.

## Environment

Same `OTEL_*` variables as the core package and `go/observability`; set by
Kustomize.

## Development

```sh
npm install        # installs deps (core is linked via file:)
npm run build      # requires ../observability-core/dist to exist
npm test
```

Note: consuming apps must import `reflect-metadata` once (NestJS requirement).