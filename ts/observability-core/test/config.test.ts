import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
	ConfigFromEnv,
	DefaultConfig,
	parseHeaders,
	validateConfig,
	EnvBatchTimeout,
	EnvEnvironment,
	EnvMetricInterval,
	EnvOTLPHeaders,
	EnvOTLPInsecure,
	EnvOTLPEndpoint,
	EnvServiceName,
	EnvServiceNamespace,
	EnvServiceVersion,
	EnvTraceSampleRatio,
} from '../src/config.js'

function withEnv(vars: Record<string, string>, fn: () => void): void {
	const prev: Record<string, string | undefined> = {}
	for (const [key, value] of Object.entries(vars)) {
		prev[key] = process.env[key]
		process.env[key] = value
	}
	try {
		fn()
	} finally {
		for (const [key, value] of Object.entries(prev)) {
			if (value === undefined) {
				delete process.env[key]
			} else {
				process.env[key] = value
			}
		}
	}
}

test('default config validates once a service name is set', () => {
	const cfg = DefaultConfig()
	cfg.serviceName = 'orders'
	validateConfig(cfg)
})

test('validation rejects out-of-range sample ratio', () => {
	const cfg = DefaultConfig()
	cfg.serviceName = 'orders'
	cfg.traceSampleRatio = 1.1
	assert.throws(() => validateConfig(cfg))
})

test('validation requires service name', () => {
	assert.throws(() => validateConfig(DefaultConfig()))
})

test('parseHeaders parses key=value pairs', () => {
	assert.deepEqual(parseHeaders('api-key=secret,x-env=prod'), { 'api-key': 'secret', 'x-env': 'prod' })
})

test('parseHeaders rejects entries without a key', () => {
	assert.throws(() => parseHeaders('nokey=value,broken'))
})

test('ConfigFromEnv parses all variables', () => {
	withEnv(
		{
			[EnvServiceName]: 'orders',
			[EnvServiceVersion]: '1.2.3',
			[EnvEnvironment]: 'production',
			[EnvServiceNamespace]: 'platform',
			[EnvOTLPEndpoint]: 'otel-gateway:4317',
			[EnvOTLPInsecure]: 'true',
			[EnvTraceSampleRatio]: '0.25',
			[EnvBatchTimeout]: '1500',
			[EnvMetricInterval]: '10000',
			[EnvOTLPHeaders]: 'api-key=secret,x-env=prod',
		},
		() => {
			const cfg = ConfigFromEnv()
			assert.equal(cfg.serviceName, 'orders')
			assert.equal(cfg.serviceVersion, '1.2.3')
			assert.equal(cfg.environment, 'production')
			assert.equal(cfg.serviceNamespace, 'platform')
			assert.equal(cfg.otlpEndpoint, 'otel-gateway:4317')
			assert.equal(cfg.otlpInsecure, true)
			assert.equal(cfg.traceSampleRatio, 0.25)
			assert.equal(cfg.batchTimeoutMs, 1500)
			assert.equal(cfg.metricIntervalMs, 10000)
			assert.equal(cfg.otlpHeaders['api-key'], 'secret')
			assert.equal(cfg.otlpHeaders['x-env'], 'prod')
		},
	)
})

test('ConfigFromEnv throws on an invalid header entry', () => {
	withEnv(
		{ [EnvServiceName]: 'orders', [EnvOTLPHeaders]: 'broken' },
		() => {
			assert.throws(() => ConfigFromEnv())
		},
	)
})