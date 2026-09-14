/**
 * NestJS LoggerService implementation that forwards log records to the OTel
 * log pipeline of the core package. trace_id / span_id are attached
 * automatically from the active span; service.name comes from the Resource.
 *
 * Can be used as a drop-in Nest logger:
 * ```ts
 * @Module({
 *   providers: [
 *     { provide: APP_FILTER, useClass: ObservabilityLoggerService, multi: true },
 *   ],
 * })
 * ```
 * or as a custom logger for `NestFactory.create(AppModule, { logger: false })`
 * with `new ObservabilityLoggerService(service)`.
 */

import { Injectable, LoggerService } from '@nestjs/common'
import type { Attributes } from '@opentelemetry/api'
import type { ObservabilityLogger } from '@vahidei/observability-core'
import type { ObservabilityService } from './observability.service.js'

type LogSeverity = 'TRACE' | 'DEBUG' | 'INFO' | 'WARNING' | 'ERROR' | 'FATAL'

function isRecord(value: unknown): value is Record<string, unknown> {
	return typeof value === 'object' && value !== null && !Array.isArray(value) && !(value instanceof Error)
}

interface ParsedArgs {
	scope?: string
	metadata?: Record<string, unknown>
}

function parseArg(value: unknown): ParsedArgs {
	if (typeof value === 'string') {
		return { scope: value }
	}
	if (isRecord(value)) {
		return { metadata: value }
	}
	return {}
}

@Injectable()
export class ObservabilityLoggerService implements LoggerService {
	constructor(
		private readonly service: ObservabilityService,
		private readonly defaultScope?: string,
	) {}

	private emit(severity: LogSeverity, message: unknown, optionalParams: unknown[]): void {
		const logger = this.service.logger()

		let attributes: Attributes = {}
		let scope: string | undefined = this.defaultScope
		for (const param of optionalParams) {
			const parsed = parseArg(param)
			if (parsed.scope !== undefined) {
				scope = parsed.scope
			}
			if (parsed.metadata !== undefined) {
				attributes = { ...attributes, ...parsed.metadata } as Attributes
			}
		}
		if (scope !== undefined && scope !== (this.defaultScope ?? '')) {
			attributes['logger.scope'] = scope
		}

		const text = typeof message === 'string' ? message : stringify(message)
		emitSeverity(logger, severity, text, attributes)
	}

	log(message: unknown, ...optionalParams: unknown[]): void {
		this.emit('INFO', message, optionalParams)
	}
	info(message: unknown, ...optionalParams: unknown[]): void {
		this.emit('INFO', message, optionalParams)
	}
	error(message: unknown, ...optionalParams: unknown[]): void {
		this.emit('ERROR', message, optionalParams)
	}
	warn(message: unknown, ...optionalParams: unknown[]): void {
		this.emit('WARNING', message, optionalParams)
	}
	debug(message: unknown, ...optionalParams: unknown[]): void {
		this.emit('DEBUG', message, optionalParams)
	}
	verbose(message: unknown, ...optionalParams: unknown[]): void {
		this.emit('TRACE', message, optionalParams)
	}
}

function stringify(value: unknown): string {
	try {
		return JSON.stringify(value) ?? String(value)
	} catch {
		return String(value)
	}
}

function emitSeverity(logger: ObservabilityLogger, severity: LogSeverity, message: string, attributes: Attributes): void {
	switch (severity) {
		case 'DEBUG':
			logger.debug(message, attributes)
			break
		case 'WARNING':
			logger.warning(message, attributes)
			break
		case 'ERROR':
			logger.error(message, attributes)
			break
		case 'FATAL':
			logger.fatal(message, attributes)
			break
		case 'TRACE':
			logger.emit('TRACE', message, null, attributes)
			break
		case 'INFO':
		default:
			logger.info(message, attributes)
			break
	}
}