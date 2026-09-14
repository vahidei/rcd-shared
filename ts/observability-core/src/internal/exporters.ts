/**
 * OTLP gRPC exporters. Mirror of go/observability/internal/exporters/exporters.go
 *
 * All three signals (trace, metric, log) are exported to the same endpoint via
 * gRPC (default port 4317), with optional custom headers and TLS toggle.
 */

import { Metadata } from '@grpc/grpc-js'
import { OTLPTraceExporter } from '@opentelemetry/exporter-trace-otlp-grpc'
import { OTLPMetricExporter } from '@opentelemetry/exporter-metrics-otlp-grpc'
import { OTLPLogExporter } from '@opentelemetry/exporter-logs-otlp-grpc'
import type { SpanExporter } from '@opentelemetry/sdk-trace'
import type { PushMetricExporter } from '@opentelemetry/sdk-metrics'
import type { LogRecordExporter } from '@opentelemetry/sdk-logs'

export interface ExporterConfig {
	endpoint: string
	insecure: boolean
	headers: Record<string, string>
}

export interface ExporterSet {
	traces: SpanExporter
	metrics: PushMetricExporter
	logs: LogRecordExporter
	shutdown(): Promise<void>
}

/** Normalizes "host:4317" into "http://host:4317" (or https when secure). */
export function exporterUrl(endpoint: string, insecure: boolean): string {
	if (endpoint.includes('://')) {
		return endpoint
	}
	return `${insecure ? 'http://' : 'https://'}${endpoint}`
}

function toMetadata(headers: Record<string, string>): Metadata {
	const metadata = new Metadata()
	for (const [key, value] of Object.entries(headers)) {
		metadata.set(key.toLowerCase(), value)
	}
	return metadata
}

export function createExporters(cfg: ExporterConfig): ExporterSet {
	const url = exporterUrl(cfg.endpoint, cfg.insecure)
	const metadata = Object.keys(cfg.headers).length > 0 ? toMetadata(cfg.headers) : undefined
	const exporterOpts = { url, metadata }

	const traces = new OTLPTraceExporter(exporterOpts)
	let metrics: PushMetricExporter
	try {
		metrics = new OTLPMetricExporter(exporterOpts)
	} catch (error) {
		void traces.shutdown()
		throw new Error(`create metric exporter: ${error}`)
	}
	let logs: LogRecordExporter
	try {
		logs = new OTLPLogExporter(exporterOpts)
	} catch (error) {
		void traces.shutdown()
		void metrics.shutdown()
		throw new Error(`create log exporter: ${error}`)
	}

	return {
		traces,
		metrics,
		logs,
		shutdown: async () => {
			const errs: string[] = []
			for (const [name, exporter] of [
				['traces', traces],
				['metrics', metrics],
				['logs', logs],
			] as const) {
				try {
					await exporter.shutdown()
				} catch (error) {
					errs.push(`${name}: ${error}`)
				}
			}
			if (errs.length > 0) {
				throw new Error(errs.join('; '))
			}
		},
	}
}