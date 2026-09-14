import { test } from 'node:test'
import assert from 'node:assert/strict'
import { trace, ROOT_CONTEXT } from '@opentelemetry/api'
import { BatchLogRecordProcessor, InMemoryLogRecordExporter, LoggerProvider } from '@opentelemetry/sdk-logs'
import { ObservabilityLogger } from '../src/logger.js'

test('logger enriches records with trace_id and span_id', async () => {
	const exporter = new InMemoryLogRecordExporter()
	const provider = new LoggerProvider({ processors: [new BatchLogRecordProcessor({ exporter })] })
	try {
		const logger = new ObservabilityLogger('orders', provider)
		const traceId = '0123456789abcdef0123456789abcdef'
		const parent = trace.setSpanContext(ROOT_CONTEXT, { traceId, spanId: 'fedcba9876543210', traceFlags: 1 })

		logger.infoContext(parent, 'order created', { 'order.id': 42 })
		await provider.forceFlush()

		const records = exporter.getFinishedLogRecords()
		assert.equal(records.length, 1)
		assert.equal(records[0].attributes['trace_id'], traceId)
		assert.equal(records[0].attributes['span_id'], 'fedcba9876543210')
		assert.equal(records[0].attributes['order.id'], 42)
	} finally {
		await provider.shutdown()
	}
})