/**
 * The public observability entrypoint. Mirror of
 * go/observability/observability.go
 */

import type { MeterProvider as ApiMeterProvider, Meter, Tracer, TracerProvider as ApiTracerProvider, TextMapPropagator } from '@opentelemetry/api'
import type { LoggerProvider as LogApiLoggerProvider } from '@opentelemetry/api-logs'
import { Config, ConfigFromEnv, validateConfig } from './config.js'
import { createResource } from './internal/resource.js'
import { createExporters, type ExporterSet } from './internal/exporters.js'
import { createProviderSet, type ProviderSet } from './internal/providers.js'
import { ObservabilityLogger } from './logger.js'
import { newPropagator } from './propagation.js'

export class Observability {
	private readonly providers: ProviderSet
	private readonly spanPropagator: TextMapPropagator
	private readonly obsLogger: ObservabilityLogger
	private shutdownOnce: Promise<void> | undefined

	constructor(cfg: Config) {
		validateConfig(cfg)

		const resource = createResource({
			serviceName: cfg.serviceName,
			serviceVersion: cfg.serviceVersion,
			environment: cfg.environment,
			serviceNamespace: cfg.serviceNamespace,
		})

		const exporters: ExporterSet = createExporters({
			endpoint: cfg.otlpEndpoint,
			insecure: cfg.otlpInsecure,
			headers: cfg.otlpHeaders,
		})

		try {
			this.providers = createProviderSet({
				traceExporter: exporters.traces,
				metricExporter: exporters.metrics,
				logExporter: exporters.logs,
				resource,
				sampleRatio: cfg.traceSampleRatio,
				batchTimeoutMs: cfg.batchTimeoutMs,
				metricIntervalMs: cfg.metricIntervalMs,
			})
		} catch (error) {
			void exporters.shutdown()
			throw error
		}

		this.spanPropagator = newPropagator()
		this.obsLogger = new ObservabilityLogger(cfg.serviceName, this.providers.loggerProvider)
	}

	tracer(name: string): Tracer {
		return this.providers.tracerProvider.getTracer(name)
	}

	meter(name: string): Meter {
		return this.providers.meterProvider.getMeter(name)
	}

	logger(): ObservabilityLogger {
		return this.obsLogger
	}

	propagator(): TextMapPropagator {
		return this.spanPropagator
	}

	get tracerProvider(): ApiTracerProvider {
		return this.providers.tracerProvider
	}

	get meterProvider(): ApiMeterProvider {
		return this.providers.meterProvider
	}

	get loggerProvider(): LogApiLoggerProvider {
		return this.providers.loggerProvider
	}

	/** Flushes and shuts down the providers. Safe to call multiple times. */
	shutdown(): Promise<void> {
		if (this.shutdownOnce === undefined) {
			this.shutdownOnce = this.providers.shutdown()
		}
		return this.shutdownOnce
	}
}

export function newObservability(cfg: Config): Observability {
	return new Observability(cfg)
}

export function newObservabilityFromEnv(): Observability {
	return new Observability(ConfigFromEnv())
}