import 'reflect-metadata'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { trace, ROOT_CONTEXT } from '@opentelemetry/api'
import { extract, inject, newPropagator } from '@vahidei/observability-core/propagation'
import { headersCarrier } from '../src/http.interceptor.js'
import { kafkaHeadersCarrier } from '../src/kafka.js'

test('http headers carrier adapts case-insensitive headers', () => {
	const carrier = headersCarrier({ Traceparent: '00-11111111111111111111111111111111-2222222222222222-01' })
	assert.equal(carrier.get('traceparent'), '00-11111111111111111111111111111111-2222222222222222-01')

	carrier.set('baggage', 'k=v')
	assert.equal(carrier.get('BAGGAGE'), 'k=v')
	assert.ok(carrier.keys().includes('baggage'))
})

test('kafka headers carrier round trip', () => {
	const traceId = '0123456789abcdef0123456789abcdef'
	const spanId = 'fedcba9876543210'
	const parent = trace.setSpanContext(ROOT_CONTEXT, { traceId, spanId, traceFlags: 1 })

	// Simulate a Kafka message headers object (buffer values, like kafkajs).
	const headers: Record<string, Buffer | string | null> = { 'x-order-id': '42' }
	const carrier = kafkaHeadersCarrier(headers)
	inject(parent, carrier, newPropagator())

	assert.equal(carrier.get('traceparent'), `00-${traceId}-${spanId}-01`)

	const got = trace.getSpanContext(extract(ROOT_CONTEXT, carrier, newPropagator()))
	assert.equal(got?.traceId, traceId)
	assert.equal(got?.spanId, spanId)
})

test('kafka headers carrier handles buffer values', () => {
	const carrier = kafkaHeadersCarrier({ 'x-bin': Buffer.from('ab') })
	assert.equal(carrier.get('x-bin'), 'ab')
	assert.ok(carrier.keys().includes('x-bin'))
})