/**
 * Kafka helpers for the adapter.
 *
 * The core package keeps Kafka instrumentation client-neutral
 * (`@vahidei/observability-core/kafka`). Kafka header values are
 * `string | Buffer | null` regardless of whether you use kafkajs or the
 * `@nestjs/microservices` Kafka transport, so these helpers adapt them to the
 * `TextMapCarrier` expected by the W3C propagator and wrap the standard NestJS
 * `ClientKafka` so existing `emit` / `send` call sites keep working.
 */

import { context } from '@opentelemetry/api'
import type { Observable } from 'rxjs'
import { catchError, finalize } from 'rxjs'
import { endSpan, inject as injectTrace, startProducer } from '@vahidei/observability-core/kafka'
import type { Observability } from '@vahidei/observability-core'
import type { TextMapCarrier } from '@vahidei/observability-core'

export type KafkaHeaderValue = Buffer | string | null | undefined
export type KafkaHeaders = Record<string, KafkaHeaderValue>

/** Adapts a Kafka `<headers>` object (string | Buffer | null values) to TextMapCarrier. */
export function kafkaHeadersCarrier(headers: KafkaHeaders): TextMapCarrier {
	const values = new Map<string, string>()
	for (const [key, value] of Object.entries(headers ?? {})) {
		if (value === undefined || value === null) {
			continue
		}
		values.set(key, typeof value === 'string' ? value : String(value))
	}
	return {
		get: (key) => values.get(key),
		set: (key, value) => {
			values.set(key, value)
			// Write back into the caller's headers object so injected keys
			// actually reach the broker (producer.send / ClientKafka emit).
			if (headers !== null && headers !== undefined) {
				headers[key] = value
			}
		},
		keys: () => [...values.keys()],
	}
}

/**
 * Something that yields the core Observability instance: either the instance
 * itself or a lazy factory. Pass `() => service.telemetry` (ObservabilityService)
 * to defer creation until the first message is sent.
 */
export type ObservabilitySource = Observability | (() => Observability)

export function resolveObservability(source: ObservabilitySource): Observability {
	return typeof source === 'function' ? source() : source
}

function isKafkaMessage(data: unknown): data is { value?: unknown; key?: unknown; headers?: KafkaHeaders } {
	return data !== null && typeof data === 'object' && ('value' in data || 'key' in data)
}

function withMessageHeaders(data: unknown, traceHeaders: Record<string, string>): unknown {
	if (isKafkaMessage(data)) {
		// Preserve already-supplied KafkaMessage shape (key/value/headers).
		return { ...data, headers: { ...data.headers, ...traceHeaders } }
	}
	// NestJS KafkaRequestSerializer only forwards headers when the emitted
	// payload is an object containing `value` (or `key`).
	return { value: data, headers: traceHeaders }
}

function topicOf(pattern: unknown): string {
	return typeof pattern === 'string' ? pattern : JSON.stringify(pattern)
}

/**
 * Wraps the standard NestJS `ClientKafka` (or any object with `emit`/`send`)
 * so every `emit(topic, data)` / `send(topic, data)` call:
 *   1. starts a PRODUCER span for the topic,
 *   2. injects `traceparent`/`tracestate`/`baggage` into the message headers,
 *   3. forwards the message as `{ value: data, headers }` (which the NestJS
 *      KafkaRequestSerializer passes through to the broker),
 *   4. ends the span when the returned observable completes / errors.
 *
 * The transport + `ClientsModule.registerAsync(...)` setup stays exactly as it
 * was — every existing call site keeps working unchanged.
 *
 * ```ts
 * // provider:
 * {
 *   provide: 'KAFKA_SERVICE',
 *   inject: [ConfigService, ObservabilityService],
 *   useFactory: (config: ConfigService, obs: ObservabilityService) => {
 *     const client = ClientProxyFactory.create({
 *       transport: Transport.KAFKA,
 *       options: { client: {...}, consumer: {...} }, // your existing options
 *     })
 *     return wrapKafkaClient(client, () => obs.telemetry)
 *   },
 * }
 * ```
 */
export function wrapKafkaClient<T extends object>(client: T, source: ObservabilitySource): T {
	return new Proxy(client, {
		get(target, prop, receiver) {
			if (prop !== 'emit' && prop !== 'send') {
				const value = Reflect.get(target, prop, receiver)
				return typeof value === 'function' ? value.bind(target) : value
			}
			return (pattern: unknown, data: unknown): Observable<unknown> => {
				const obs = resolveObservability(source)
				const topic = topicOf(pattern)
				const started = startProducer(context.active(), obs, topic)
				const traceHeaders: Record<string, string> = {}
				injectTrace(started.ctx, kafkaHeadersCarrier(traceHeaders), obs.propagator())

				const sendFn = Reflect.get(target, prop, receiver) as (p: unknown, d: unknown) => Observable<unknown>
				const call$ = sendFn.call(target, pattern, withMessageHeaders(data, traceHeaders))

				let sendError: unknown
				return call$.pipe(
					catchError((error) => {
						sendError = error
						throw error
					}),
					finalize(() => endSpan(started.span, sendError)),
				)
			}
		},
	})
}