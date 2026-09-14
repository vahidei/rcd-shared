/**
 * Propagation (W3C Trace Context + W3C Baggage).
 *
 * TypeScript mirror of the propagator built in go/observability/observability.go
 * and the client-neutral carrier helpers in go/observability/kafka/carrier.go.
 *
 * The default propagator is a composite of W3C TraceContext (writes/reads
 * `traceparent`/`tracestate`) and W3C Baggage (writes/reads `baggage`).
 */

import { CompositePropagator, W3CBaggagePropagator, W3CTraceContextPropagator } from '@opentelemetry/core'
import type { Context, TextMapGetter, TextMapPropagator, TextMapSetter } from '@opentelemetry/api'

/**
 * Carrier abstraction used by Kafka payloads, gRPC metadata and HTTP headers.
 * Mirrors the `Carrier` type of go/observability/kafka/carrier.go.
 */
export interface TextMapCarrier {
	get(key: string): string | undefined
	set(key: string, value: string): void
	keys(): string[]
}

/** Composite of W3C TraceContext and W3C Baggage propagators. */
export function newPropagator(): TextMapPropagator {
	return new CompositePropagator({
		propagators: [new W3CTraceContextPropagator(), new W3CBaggagePropagator()],
	})
}

export const defaultCarrierGetter: TextMapGetter = {
	get: (carrier: TextMapCarrier, key: string) => carrier.get(key),
	keys: (carrier: TextMapCarrier) => carrier.keys(),
}

export const defaultCarrierSetter: TextMapSetter = {
	set: (carrier: TextMapCarrier, key: string, value: string) => {
		carrier.set(key, value)
	},
}

/**
 * Injects the trace context from `context` into `carrier`.
 */
export function inject(context: Context, carrier: TextMapCarrier, propagator: TextMapPropagator = newPropagator()): void {
	propagator.inject(context, carrier, defaultCarrierSetter)
}

/**
 * Extracts trace context from `carrier` into a child context.
 */
export function extract(context: Context, carrier: TextMapCarrier, propagator: TextMapPropagator = newPropagator()): Context {
	return propagator.extract(context, carrier, defaultCarrierGetter)
}