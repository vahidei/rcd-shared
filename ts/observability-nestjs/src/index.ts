/**
 * Public surface of @vahidei/observability-nestjs.
 */

export { ObservabilityModule } from './module.js'
export { ObservabilityService } from './observability.service.js'
export {
	ObservabilityHttpInterceptor,
	headersCarrier,
	httpInstrumentationScope,
} from './http.interceptor.js'
export { ObservabilityLoggerService } from './logger.js'
export {
	grpcClientInterceptors,
	grpcServerInterceptors,
	extractMetadata,
	injectMetadata,
	metadataCarrier,
	startGrpcClientSpan,
	startGrpcServerSpan,
	endGrpcSpan,
	grpcInstrumentationScope,
} from './grpc.js'
export {
	kafkaHeadersCarrier,
	wrapKafkaClient,
	resolveObservability,
	type KafkaHeaders,
	type KafkaHeaderValue,
	type ObservabilitySource,
} from './kafka.js'
export {
	captureActivePersistedHeaders,
	extractPersistedHeaders,
	injectPersistedHeaders,
	persistedHeadersCarrier,
	withPersistedHeaders,
	type PersistedHeaders,
} from '@vahidei/observability-core'
export {
	ObservabilityModuleOptionsToken,
	OBSERVABILITY_DEFAULT_OPTIONS,
	type ObservabilityModuleOptions,
} from './observability-options.js'