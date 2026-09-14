/**
 * Client-neutral Kafka instrumentation. Mirror of go/observability/kafka/.
 *
 * - `inject` / `injectContext` / `extract` propagate the trace context
 *   through the message headers via the W3C propagators (`traceparent`,
 *   `tracestate`, `baggage`).
 * - `startProducer` / `startConsumer` start a span around the send / process
 *   phases with the standard `messaging.*` attributes.
 *
 * The package does not depend on any Kafka client, so it works with whichever
 * client the service uses (mirror of the Go design).
 */

import { SpanKind, SpanStatusCode, trace, type Attributes, type Context, type Span } from '@opentelemetry/api'
import type { Observability } from './observability.js'
import { extract as extractFromCarrier, inject as injectToCarrier, newPropagator, type TextMapCarrier } from './propagation.js'

export const instrumentationScope = 'rcd/observability/kafka'

/** Same shape as Go's kafka.Carrier. */
export type Carrier = TextMapCarrier

export function inject(ctx: Context, carrier: Carrier, propagator = newPropagator()): void {
	injectToCarrier(ctx, carrier, propagator)
}

export function injectContext(ctx: Context, obs: Observability | null, carrier: Carrier): void {
	if (obs !== null && obs !== undefined) {
		injectToCarrier(ctx, carrier, obs.propagator())
	}
}

export function extract(ctx: Context, carrier: Carrier, propagator = newPropagator()): Context {
	return extractFromCarrier(ctx, carrier, propagator)
}

export interface StartedSpan {
	ctx: Context
	span: Span
}

function messagingAttributes(operation: string, topic: string, extra: Attributes = {}): Attributes {
	return {
		'messaging.system': 'kafka',
		'messaging.destination.name': topic,
		'messaging.operation.name': operation,
		'messaging.operation.type': operation,
		...extra,
	}
}

/** Starts a PRODUCER span for `send <topic>`. Call `inject` with its context. */
export function startProducer(parent: Context, obs: Observability, topic: string): StartedSpan {
	const span = obs
		.tracer(instrumentationScope)
		.startSpan(`send ${topic}`, { kind: SpanKind.PRODUCER, attributes: messagingAttributes('send', topic) }, parent)
	return { ctx: trace.setSpan(parent, span), span }
}

/** Starts a CONSUMER span for `process <topic>`. Call with the extracted context. */
export function startConsumer(parent: Context, obs: Observability, topic: string, consumerGroup: string): StartedSpan {
	const span = obs
		.tracer(instrumentationScope)
		.startSpan(
			`process ${topic}`,
			{
				kind: SpanKind.CONSUMER,
				attributes: messagingAttributes('process', topic, {
					'messaging.consumer.group.name': consumerGroup,
				}),
			},
			parent,
		)
	return { ctx: trace.setSpan(parent, span), span }
}

/** Ends the span, recording the error and setting an error status when provided. */
export function endSpan(span: Span, err?: unknown): void {
	if (err !== undefined && err !== null) {
		const exception = err instanceof Error ? err : new Error(String(err))
		span.recordException(exception)
		span.setStatus({ code: SpanStatusCode.ERROR })
	}
	span.end()
}