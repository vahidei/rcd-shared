import 'reflect-metadata'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { Metadata } from '@grpc/grpc-js'
import { trace, ROOT_CONTEXT } from '@opentelemetry/api'
import { extract, inject, newPropagator } from '@vahidei/observability-core/propagation'
import { metadataCarrier } from '../src/grpc.js'

test('grpc metadata propagation round trip', () => {
	const traceId = '0123456789abcdef0123456789abcdef'
	const spanId = 'fedcba9876543210'
	const parent = trace.setSpanContext(ROOT_CONTEXT, { traceId, spanId, traceFlags: 1 })

	const metadata = new Metadata()
	inject(parent, metadataCarrier(metadata), newPropagator())

	assert.deepEqual(metadata.get('traceparent'), [`00-${traceId}-${spanId}-01`])

	const got = trace.getSpanContext(extract(ROOT_CONTEXT, metadataCarrier(metadata), newPropagator()))
	assert.equal(got?.traceId, traceId)
	assert.equal(got?.spanId, spanId)
})