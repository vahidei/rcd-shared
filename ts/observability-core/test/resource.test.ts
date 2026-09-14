import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createResource } from '../src/internal/resource.js'

test('resource carries the service attributes', () => {
	const res = createResource({
		serviceName: 'orders',
		serviceVersion: '1.2.3',
		environment: 'production',
		serviceNamespace: 'platform',
	})
	const attrs = res.attributes
	assert.equal(attrs['service.name'], 'orders')
	assert.equal(attrs['service.version'], '1.2.3')
	assert.equal(attrs['deployment.environment.name'], 'production')
	assert.equal(attrs['service.namespace'], 'platform')
})