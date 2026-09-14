/**
 * Provider construction (trace, metric, log). Mirror of
 * go/observability/internal/providers/providers.go
 */

import { type TracerProvider, type SpanExporter, BatchSpanProcessor, ParentBasedSampler, TracerProvider as SdkTracerProvider, TraceIdRatioBasedSampler } from '@opentelemetry/sdk-trace'
import { type MeterProvider, type PushMetricExporter, MeterProvider as SdkMeterProvider, PeriodicExportingMetricReader } from '@opentelemetry/sdk-metrics'
import { type LoggerProvider, type LogRecordExporter, BatchLogRecordProcessor, LoggerProvider as SdkLoggerProvider } from '@opentelemetry/sdk-logs'
import type { Resource } from '@opentelemetry/resources'

export interface ProvidersConfig {
	traceExporter: SpanExporter
	metricExporter: PushMetricExporter
	logExporter: LogRecordExporter
	resource: Resource
	sampleRatio: number
	batchTimeoutMs: number
	metricIntervalMs: number
	metricExportTimeoutMs?: number
}

export interface ProviderSet {
	tracerProvider: TracerProvider
	meterProvider: MeterProvider
	loggerProvider: LoggerProvider
	shutdown(): Promise<void>
}

async function shutdownProviders(tracer: TracerProvider, meter: MeterProvider, logger: LoggerProvider): Promise<void> {
	const errs: string[] = []
	for (const [name, provider] of [
		['logger', logger],
		['meter', meter],
		['tracer', tracer],
	] as const) {
		try {
			await provider.shutdown()
		} catch (error) {
			errs.push(`${name}: ${error}`)
		}
	}
	if (errs.length > 0) {
		throw new Error(errs.join('; '))
	}
}

export function createProviderSet(cfg: ProvidersConfig): ProviderSet {
	if (cfg.traceExporter === undefined || cfg.metricExporter === undefined || cfg.logExporter === undefined) {
		throw new Error('all telemetry exporters are required')
	}

	// Parent-based decision with a trace-id-ratio sampler at the root,
	// mirroring go's ParentBased(TraceIDRatioBased(ratio)).
	const sampler = new ParentBasedSampler({
		root: new TraceIdRatioBasedSampler(cfg.sampleRatio),
	})

	const tracerProvider = new SdkTracerProvider({
		resource: cfg.resource,
		sampler,
		spanProcessors: [
			new BatchSpanProcessor({ exporter: cfg.traceExporter, scheduledDelayMillis: cfg.batchTimeoutMs }),
		],
	})

	const metricReader = new PeriodicExportingMetricReader({
		exporter: cfg.metricExporter,
		exportIntervalMillis: cfg.metricIntervalMs,
		exportTimeoutMillis: cfg.metricExportTimeoutMs ?? Math.min(cfg.metricIntervalMs, 30_000),
	})
	const meterProvider = new SdkMeterProvider({ resource: cfg.resource, readers: [metricReader] })

	const loggerProvider = new SdkLoggerProvider({
		resource: cfg.resource,
		processors: [new BatchLogRecordProcessor({ exporter: cfg.logExporter })],
	})

	return {
		tracerProvider,
		meterProvider,
		loggerProvider,
		shutdown: () => shutdownProviders(tracerProvider, meterProvider, loggerProvider),
	}
}