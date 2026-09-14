/**
 * Resource construction. Mirror of go/observability/internal/resource/resource.go
 */

import {
	detectResources,
	envDetector,
	hostDetector,
	osDetector,
	processDetector,
	resourceFromAttributes,
	type Resource,
} from '@opentelemetry/resources'

export interface ResourceConfig {
	serviceName: string
	serviceVersion: string
	environment: string
	serviceNamespace: string
}

/**
 * Builds the service Resource. Auto-detection (env, host, os, process,
 * telemetry.sdk.* via the detectors) is merged with the explicit service
 * attributes; explicit attributes win on collisions.
 *
 * The same Resource is shared by the trace, metric and log providers so that
 * service.name / service.version appear identically in all signals.
 */
export function createResource(cfg: ResourceConfig): Resource {
	const detected = detectResources({
		detectors: [envDetector, hostDetector, osDetector, processDetector],
	})
	const explicit = resourceFromAttributes({
		'service.name': cfg.serviceName,
		'service.version': cfg.serviceVersion,
		'deployment.environment.name': cfg.environment,
		'service.namespace': cfg.serviceNamespace,
	})
	return detected.merge(explicit)
}