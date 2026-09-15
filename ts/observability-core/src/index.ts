/**
 * Public surface of @vahidei/observability-core.
 *
 * Mirrors the public API of go/observability, plus a kafka subpath
 * (`@vahidei/observability-core/kafka`) for the client-neutral Kafka
 * instrumentation and `testutil` for tests.
 *
 * Implementation details (resource/exporters/providers) live under src/internal
 * and are intentionally not exported here.
 */

export {
	DefaultConfig,
	ConfigFromEnv,
	parseHeaders,
	validateConfig,
	EnvServiceName,
	EnvServiceVersion,
	EnvEnvironment,
	EnvServiceNamespace,
	EnvOTLPEndpoint,
	EnvOTLPInsecure,
	EnvTraceSampleRatio,
	EnvBatchTimeout,
	EnvMetricInterval,
	EnvOTLPHeaders,
	type Config,
} from './config.js'

export { Observability, newObservability, newObservabilityFromEnv } from './observability.js'
export { ObservabilityLogger, LogSeverity, type LogSeverity as LogSeverityType } from './logger.js'
export {
	captureActivePersistedHeaders,
	defaultCarrierGetter,
	defaultCarrierSetter,
	extract,
	extractPersistedHeaders,
	inject,
	injectPersistedHeaders,
	newPropagator,
	persistedHeadersCarrier,
	withPersistedHeaders,
	type PersistedHeaders,
	type TextMapCarrier,
} from './propagation.js'
export { registerContextManager, unregisterContextManager } from './context-manager.js'