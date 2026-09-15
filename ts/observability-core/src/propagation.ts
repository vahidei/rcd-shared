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
import { context } from '@opentelemetry/api'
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

/**
 * A plain object used to persist the W3C trace context (e.g. the `headers`
 * JSONB column of an outbox row) across an async boundary, so the dispatcher
 * can continue the trace of the request that created the record.
 */
export type PersistedHeaders = Record<string, string>

/** Adapts a plain persistable headers object to a `TextMapCarrier`. */
export function persistedHeadersCarrier(headers: PersistedHeaders): TextMapCarrier {
	return {
		get: (key: string) => headers[key],
		set: (key: string, value: string) => {
			if (value !== undefined && value !== null && value !== '') {
				headers[key] = value
			}
		},
		keys: () => Object.keys(headers),
	}
}

/**
 * Captures the currently active trace context into a persistable headers
 * object. Returns `{}` when no trace is active.
 */
export function captureActivePersistedHeaders(propagator: TextMapPropagator = newPropagator()): PersistedHeaders {
	const headers: PersistedHeaders = {}
	inject(context.active(), persistedHeadersCarrier(headers), propagator)
	return headers
}

/** Injects the trace context from `ctx` into a persistable headers object. */
export function injectPersistedHeaders(ctx: Context, headers: PersistedHeaders, propagator: TextMapPropagator = newPropagator()): void {
	inject(ctx, persistedHeadersCarrier(headers), propagator)
}

/**
 * Extracts the trace context previously persisted in `headers` back into a
 * child context. Falls back to `ctx` when no valid traceparent is present.
 */
export function extractPersistedHeaders(ctx: Context, headers: PersistedHeaders, propagator: TextMapPropagator = newPropagator()): Context {
	return extract(ctx, persistedHeadersCarrier(headers), propagator)
}

/**
 * Runs `fn` inside the context restored from the persisted headers, so spans
 * and logs created inside it (e.g. a Kafka PRODUCER span) keep the original
 * trace intact across the outbox cron boundary.
 */
export async function withPersistedHeaders<T>(
	headers: PersistedHeaders,
	fn: () => Promise<T>,
	propagator: TextMapPropagator = newPropagator(),
): Promise<T> {
	return context.with(extract(context.active(), persistedHeadersCarrier(headers), propagator), fn)
}