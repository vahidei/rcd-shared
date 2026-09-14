/**
 * OTel log appender. Mirror of the go otelslog bridge usage in
 * go/observability/observability.go.
 *
 * Unlike Go's otelslog bridge (which auto-injects trace info), this appender
 * enriches each log record explicitly with trace_id / span_id taken from the
 * span in scope (the given Context, or the currently active one).
 * service.name / service.version come from the Resource attached to the
 * LoggerProvider, so they appear on every exported log record.
 */

import { context, trace, type Attributes, type Context } from '@opentelemetry/api'
import { SeverityNumber } from '@opentelemetry/api-logs'
import type { Logger } from '@opentelemetry/api-logs'
import type { LoggerProvider } from '@opentelemetry/sdk-logs'

export const LogSeverity = Object.freeze({
	TRACE: 'TRACE',
	DEBUG: 'DEBUG',
	INFO: 'INFO',
	WARNING: 'WARNING',
	ERROR: 'ERROR',
	FATAL: 'FATAL',
})
export type LogSeverity = (typeof LogSeverity)[keyof typeof LogSeverity]

const SEVERITY_TEXT_TO_NUMBER: Record<LogSeverity, SeverityNumber> = {
	[LogSeverity.TRACE]: SeverityNumber.TRACE,
	[LogSeverity.DEBUG]: SeverityNumber.DEBUG,
	[LogSeverity.INFO]: SeverityNumber.INFO,
	[LogSeverity.WARNING]: SeverityNumber.WARN,
	[LogSeverity.ERROR]: SeverityNumber.ERROR,
	[LogSeverity.FATAL]: SeverityNumber.FATAL,
}

export class ObservabilityLogger {
	private readonly logger: Logger

	constructor(
		private readonly name: string,
		loggerProvider: LoggerProvider,
		private readonly defaultAttributes: Attributes = {},
	) {
		this.logger = loggerProvider.getLogger(name)
	}

	get loggerName(): string {
		return this.name
	}

	emit(severity: LogSeverity, message: string, parent: Context | null, attributes: Attributes = {}): void {
		const ctx = parent ?? context.active()
		const merged: Attributes = { ...this.defaultAttributes }

		const spanContext = trace.getSpanContext(ctx)
		if (spanContext !== undefined) {
			if (spanContext.traceId !== undefined && spanContext.traceId !== '') {
				merged['trace_id'] = spanContext.traceId
			}
			if (spanContext.spanId !== undefined && spanContext.spanId !== '') {
				merged['span_id'] = spanContext.spanId
			}
		}

		Object.assign(merged, attributes)

		this.logger.emit({
			severityText: severity,
			severityNumber: SEVERITY_TEXT_TO_NUMBER[severity],
			body: message,
			attributes: merged,
			context: ctx,
		})
	}

	info(message: string, attributes?: Attributes): void {
		this.emit(LogSeverity.INFO, message, null, attributes)
	}
	infoContext(ctx: Context, message: string, attributes?: Attributes): void {
		this.emit(LogSeverity.INFO, message, ctx, attributes)
	}
	debug(message: string, attributes?: Attributes): void {
		this.emit(LogSeverity.DEBUG, message, null, attributes)
	}
	debugContext(ctx: Context, message: string, attributes?: Attributes): void {
		this.emit(LogSeverity.DEBUG, message, ctx, attributes)
	}
	warning(message: string, attributes?: Attributes): void {
		this.emit(LogSeverity.WARNING, message, null, attributes)
	}
	warningContext(ctx: Context, message: string, attributes?: Attributes): void {
		this.emit(LogSeverity.WARNING, message, ctx, attributes)
	}
	error(message: string, attributes?: Attributes): void {
		this.emit(LogSeverity.ERROR, message, null, attributes)
	}
	errorContext(ctx: Context, message: string, attributes?: Attributes): void {
		this.emit(LogSeverity.ERROR, message, ctx, attributes)
	}
	fatal(message: string, attributes?: Attributes): void {
		this.emit(LogSeverity.FATAL, message, null, attributes)
	}
	fatalContext(ctx: Context, message: string, attributes?: Attributes): void {
		this.emit(LogSeverity.FATAL, message, ctx, attributes)
	}
}