import { test } from 'node:test'
import assert from 'node:assert/strict'
import { context, trace, ROOT_CONTEXT } from '@opentelemetry/api'
import { registerContextManager, unregisterContextManager } from '../src/context-manager.js'
import { extract, inject } from '../src/propagation.js'
import { MapCarrier } from '../src/testutil.js'

test('inject/extract preserves trace context', () => {
	const traceId = '0123456789abcdef0123456789abcdef'
	const spanId = 'fedcba9876543210'
	const parent = trace.setSpanContext(ROOT_CONTEXT, { traceId, spanId, traceFlags: 1 })

	const carrier = new MapCarrier()
	inject(parent, carrier)

	assert.equal(carrier.get('traceparent'), `00-${traceId}-${spanId}-01`)

	const got = trace.getSpanContext(extract(ROOT_CONTEXT, carrier))
	assert.equal(got?.traceId, traceId)
	assert.equal(got?.spanId, spanId)
})

test('context manager keeps the span active across awaits', async () => {
	assert.equal(registerContextManager(), true)
	try {
		const traceId = 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa'
		const spanId = 'bbbbbbbbbbbbbbbb'
		const parent = trace.setSpanContext(ROOT_CONTEXT, { traceId, spanId, traceFlags: 1 })

		const active = await context.with(parent, async () => {
			await Promise.resolve()
			return trace.getActiveSpan() !== undefined
		})
		assert.equal(active, true)
	} finally {
		unregisterContextManager()
	}
})