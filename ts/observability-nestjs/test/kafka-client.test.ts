import 'reflect-metadata'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { firstValueFrom, of } from 'rxjs'
import { AlwaysOnSampler, TracerProvider } from '@opentelemetry/sdk-trace'
import type { Observability } from '@vahidei/observability-core'
import { newPropagator } from '@vahidei/observability-core/propagation'
import { wrapKafkaClient } from '../src/kafka.js'

function fakeObservability(): Observability {
	// A real SDK tracer (no exporters) is enough to produce real span contexts
	// for the traceparent header. AlwaysOnSampler keeps the spans recorded.
	const tracerProvider = new TracerProvider({ sampler: new AlwaysOnSampler() })
	return {
		tracer: (name: string) => tracerProvider.getTracer(name),
		propagator: () => newPropagator(),
	} as unknown as Observability
}

test('wrapKafkaClient injects traceparent and wraps the payload', async () => {
	let captured: unknown
	const client = {
		emit: (_pattern: string, data: unknown) => {
			captured = data
			return of({ ok: true })
		},
		send: (_pattern: string, _data: unknown) => of('reply'),
	}
	const wrapped = wrapKafkaClient(client, fakeObservability())

	await firstValueFrom(wrapped.emit('orders.created', { orderId: 1 }))

	const message = captured as { value: unknown; headers: Record<string, string> }
	assert.deepEqual(message.value, { orderId: 1 })
	assert.match(message.headers['traceparent'], /^00-[0-9a-f]{32}-[0-9a-f]{16}-01$/)
})

test('wrapKafkaClient preserves an existing KafkaMessage shape', async () => {
	let captured: unknown
	const client = {
		emit: (_pattern: string, data: unknown) => {
			captured = data
			return of('ok')
		},
	}
	const wrapped = wrapKafkaClient(client, fakeObservability())

	await firstValueFrom(wrapped.emit('orders.created', { key: 'k1', value: 'payload', headers: { 'x-existing': 'yes' } }))

	const message = captured as { key: string; value: string; headers: Record<string, string> }
	assert.equal(message.key, 'k1')
	assert.equal(message.value, 'payload')
	assert.equal(message.headers['x-existing'], 'yes')
	assert.ok(message.headers['traceparent'])
})