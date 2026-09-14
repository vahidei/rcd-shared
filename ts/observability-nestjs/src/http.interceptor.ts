/**
 * Global HTTP interceptor: extracts the W3C trace context from the request
 * headers, creates a SERVER span for the request (with http.* attributes),
 * runs the handler inside the span context/scope, and ends the span with the
 * response status.
 */

import { Injectable, NestInterceptor, ExecutionContext, CallHandler } from '@nestjs/common'
import { from, firstValueFrom, Observable } from 'rxjs'
import { SpanKind, SpanStatusCode, context, trace, type Attributes } from '@opentelemetry/api'
import { extract, type TextMapCarrier } from '@vahidei/observability-core'
import type { IncomingHttpHeaders, IncomingMessage, ServerResponse } from 'node:http'
import { ObservabilityService } from './observability.service.js'

export const httpInstrumentationScope = 'rcd/observability/http'

/**
 * Adapts Node's incoming HTTP headers (case-insensitive, possibly
 * multi-valued) to the TextMapCarrier expected by the propagator.
 */
export function headersCarrier(headers: IncomingHttpHeaders): TextMapCarrier {
	const values = new Map<string, string>()
	for (const [key, value] of Object.entries(headers ?? {})) {
		if (value === undefined) {
			continue
		}
		values.set(key.toLowerCase(), Array.isArray(value) ? value[value.length - 1] : value)
	}
	return {
		get: (key) => values.get(key.toLowerCase()),
		set: (key, value) => {
			values.set(key.toLowerCase(), value)
		},
		keys: () => [...values.keys()],
	}
}

function requestPath(req: IncomingMessage): string {
	const route = (req as { route?: { path?: unknown } }).route?.path
	if (typeof route === 'string' && route !== '') {
		return route
	}
	const originalUrl = (req as { originalUrl?: unknown }).originalUrl
	if (typeof originalUrl === 'string' && originalUrl !== '') {
		return originalUrl
	}
	return req.url ?? '/'
}

@Injectable()
export class ObservabilityHttpInterceptor implements NestInterceptor {
	constructor(private readonly service: ObservabilityService) {}

	intercept(executionContext: ExecutionContext, next: CallHandler): Observable<unknown> {
		const req = executionContext.switchToHttp().getRequest<IncomingMessage>()
		const res = executionContext.switchToHttp().getResponse<ServerResponse>()
		const obs = this.service.telemetry

		const route = requestPath(req)
		const attributes: Attributes = { 'http.route': route }
		if (req.method !== undefined) {
			attributes['http.request.method'] = req.method
		}
		const host = typeof req.headers?.host === 'string' ? req.headers.host : undefined
		if (host !== undefined) {
			attributes['server.address'] = host
		}

		const parent = extract(context.active(), headersCarrier(req.headers), obs.propagator())
		const span = obs
			.tracer(httpInstrumentationScope)
			.startSpan(`${req.method ?? 'HTTP'} ${route}`, { kind: SpanKind.SERVER, attributes }, parent)
		const spanContext = trace.setSpan(parent, span)

		return from(
			(async () => {
				try {
					const value = await context.with(spanContext, async () => await firstValueFrom(next.handle()))
					const status = res.statusCode
					if (typeof status === 'number') {
						span.setAttribute('http.response.status_code', status)
					}
					return value
				} catch (error) {
					span.recordException(error instanceof Error ? error : new Error(String(error)))
					span.setStatus({ code: SpanStatusCode.ERROR })
					throw error
				} finally {
					span.end()
				}
			})() as Promise<unknown>,
		)
	}
}