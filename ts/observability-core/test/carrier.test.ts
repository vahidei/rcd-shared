import { after, before, test } from 'node:test'
import assert from 'node:assert/strict'
import { context, trace, ROOT_CONTEXT } from '@opentelemetry/api'
import { registerContextManager, unregisterContextManager } from '../src/context-manager.js'
import {
	extract,
	inject,
	captureActivePersistedHeaders,
	extractPersistedHeaders,
	injectPersistedHeaders,
	withPersistedHeaders,
} from '../src/propagation.js'
import { MapCarrier } from '../src/testutil.js'

// registerContextManager cannot replace a different global manager, so the
// manager is registered once per test file and removed once at the end.
before(() => {
	registerContextManager()
})
after(() => {
	unregisterContextManager()
})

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
	const traceId = 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa'
	const spanId = 'bbbbbbbbbbbbbbbb'
	const parent = trace.setSpanContext(ROOT_CONTEXT, { traceId, spanId, traceFlags: 1 })

	const active = await context.with(parent, async () => {
		await Promise.resolve()
		return trace.getActiveSpan() !== undefined
	})
	assert.equal(active, true)
})

test('persisted headers capture, restore and keep the trace in scope', async () => {
	const traceId = '0123456789abcdef0123456789abcdef'
	const spanId = 'fedcba9876543210'
	const parent = trace.setSpanContext(ROOT_CONTEXT, { traceId, spanId, traceFlags: 1 })

	const headers: Record<string, string> = {}
	injectPersistedHeaders(parent, headers)
	assert.equal(headers.traceparent, `00-${traceId}-${spanId}-01`)

	const restored = extractPersistedHeaders(ROOT_CONTEXT, headers)
	const got = trace.getSpanContext(restored)
	assert.equal(got?.traceId, traceId)
	assert.equal(got?.spanId, spanId)

	// withPersistedHeaders restores it as the active context across awaits.
	const activeTraceId = await withPersistedHeaders(headers, async () => {
		await Promise.resolve()
		return trace.getSpanContext(context.active())?.traceId
	})
	assert.equal(activeTraceId, traceId)
})

test('captureActivePersistedHeaders injects the active context', () => {
	// No trace active -> empty result.
	let headers: Record<string, string> = captureActivePersistedHeaders()
	assert.deepEqual(headers, {})

	// Active trace -> traceparent persisted.
	const traceId = '0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f'
	const spanId = 'abcdefabcdefabcd'
	const parent = trace.setSpanContext(ROOT_CONTEXT, { traceId, spanId, traceFlags: 1 })
	context.with(parent, () => {
		headers = captureActivePersistedHeaders()
	})
	assert.equal(headers.traceparent, `00-${traceId}-${spanId}-01`)
})

test('persisted headers helpers are no-ops without a valid trace', () => {
	const headers: Record<string, string> = {}
	injectPersistedHeaders(ROOT_CONTEXT, headers)
	assert.deepEqual(headers, {})
	assert.equal(trace.getSpanContext(extractPersistedHeaders(ROOT_CONTEXT, headers)), undefined)

	let executed = false
	withPersistedHeaders(headers, async () => {
		executed = true
	})
	assert.equal(executed, true)
})