/**
 * Configuration for the observability package.
 *
 * TypeScript mirror of go/observability/config.go. Env-var names and defaults
 * are identical so that the same Kustomize / Helm environment works for both
 * Go and TypeScript services on the platform.
 */

export const EnvServiceName = 'OTEL_SERVICE_NAME'
export const EnvServiceVersion = 'OTEL_SERVICE_VERSION'
export const EnvEnvironment = 'OTEL_DEPLOYMENT_ENVIRONMENT'
export const EnvServiceNamespace = 'OTEL_SERVICE_NAMESPACE'
export const EnvOTLPEndpoint = 'OTEL_EXPORTER_OTLP_ENDPOINT'
export const EnvOTLPInsecure = 'OTEL_EXPORTER_OTLP_INSECURE'
export const EnvTraceSampleRatio = 'OTEL_TRACE_SAMPLE_RATIO'
export const EnvBatchTimeout = 'OTEL_BSP_SCHEDULE_DELAY'
export const EnvMetricInterval = 'OTEL_METRIC_EXPORT_INTERVAL'
export const EnvOTLPHeaders = 'OTEL_EXPORTER_OTLP_HEADERS'

export interface Config {
	serviceName: string
	serviceVersion: string
	environment: string
	serviceNamespace: string
	otlpEndpoint: string
	otlpInsecure: boolean
	otlpHeaders: Record<string, string>
	traceSampleRatio: number
	batchTimeoutMs: number
	metricIntervalMs: number
}

export function DefaultConfig(): Config {
	return {
		serviceName: '',
		serviceVersion: '',
		environment: '',
		serviceNamespace: '',
		otlpEndpoint: 'otel-gateway.observability.svc.cluster.local:4317',
		otlpInsecure: true,
		otlpHeaders: {},
		traceSampleRatio: 1.0,
		batchTimeoutMs: 5 * 1000,
		metricIntervalMs: 15 * 1000,
	}
}

/**
 * Throws an Error if the configuration is invalid. Mirrors cfg.Validate().
 */
export function validateConfig(cfg: Config): void {
	const errs: string[] = []
	if (cfg.serviceName.trim() === '') {
		errs.push('service name is required')
	}
	if (cfg.otlpEndpoint.trim() === '') {
		errs.push('OTLP endpoint is required')
	}
	if (cfg.traceSampleRatio < 0 || cfg.traceSampleRatio > 1) {
		errs.push('trace sample ratio must be between 0 and 1')
	}
	if (cfg.batchTimeoutMs <= 0) {
		errs.push('batch timeout must be positive')
	}
	if (cfg.metricIntervalMs <= 0) {
		errs.push('metric interval must be positive')
	}
	if (errs.length > 0) {
		throw new Error(errs.join('; '))
	}
}

/**
 * Parses "key=value,key2=value2" into a map. Throws on malformed entries.
 */
export function parseHeaders(value: string): Record<string, string> {
	const headers: Record<string, string> = {}
	for (const raw of value.split(',')) {
		const item = raw.trim()
		if (item === '') {
			continue
		}
		const idx = item.indexOf('=')
		if (idx < 0) {
			throw new Error(`invalid header ${JSON.stringify(item)}`)
		}
		const key = item.slice(0, idx).trim()
		const val = item.slice(idx + 1).trim()
		if (key === '') {
			throw new Error(`invalid header ${JSON.stringify(item)}`)
		}
		headers[key] = val
	}
	return headers
}

function parseBool(name: string, value: string): boolean {
	const v = value.trim().toLowerCase()
	if (v === 'true' || v === '1') return true
	if (v === 'false' || v === '0') return false
	throw new Error(`${name}: invalid bool ${JSON.stringify(value)}`)
}

function parseFloat(name: string, value: string): number {
	const n = Number(value.trim())
	if (Number.isNaN(n)) {
		throw new Error(`${name}: invalid float ${JSON.stringify(value)}`)
	}
	return n
}

function parseIntMs(name: string, value: string): number {
	const n = Number(value.trim())
	if (Number.isNaN(n) || !Number.isInteger(n)) {
		throw new Error(`${name}: invalid integer ${JSON.stringify(value)}`)
	}
	return n
}

/**
 * Builds a Config from the OTEL_* environment variables.
 * Throws on parse or validation errors (mirrors (Config, error) in Go).
 */
export function ConfigFromEnv(): Config {
	const cfg = DefaultConfig()

	cfg.serviceName = (process.env[EnvServiceName] ?? '').trim()
	cfg.serviceVersion = (process.env[EnvServiceVersion] ?? '').trim()
	cfg.environment = (process.env[EnvEnvironment] ?? '').trim()
	cfg.serviceNamespace = (process.env[EnvServiceNamespace] ?? '').trim()

	const endpoint = (process.env[EnvOTLPEndpoint] ?? '').trim()
	if (endpoint !== '') {
		cfg.otlpEndpoint = endpoint
	}

	const insecure = (process.env[EnvOTLPInsecure] ?? '').trim()
	if (insecure !== '') {
		cfg.otlpInsecure = parseBool(EnvOTLPInsecure, insecure)
	}

	const ratio = (process.env[EnvTraceSampleRatio] ?? '').trim()
	if (ratio !== '') {
		cfg.traceSampleRatio = parseFloat(EnvTraceSampleRatio, ratio)
	}

	const batch = (process.env[EnvBatchTimeout] ?? '').trim()
	if (batch !== '') {
		cfg.batchTimeoutMs = parseIntMs(EnvBatchTimeout, batch)
	}

	const interval = (process.env[EnvMetricInterval] ?? '').trim()
	if (interval !== '') {
		cfg.metricIntervalMs = parseIntMs(EnvMetricInterval, interval)
	}

	const headers = (process.env[EnvOTLPHeaders] ?? '').trim()
	if (headers !== '') {
		cfg.otlpHeaders = parseHeaders(headers)
	}

	validateConfig(cfg)
	return cfg
}