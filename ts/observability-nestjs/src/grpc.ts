/**
 * gRPC observability for grpc-js based transports (the transport used by
 * NestJS gRPC).
 *
 * - `injectMetadata` / `extractMetadata` operate on `grpc.Metadata` so you can
 *   propagate the W3C trace context through gRPC metadata headers
 *   (`traceparent`, `tracestate`, `baggage`).
 * - `grpcServerInterceptors` / `grpcClientInterceptors` return interceptor
 *   arrays wired to create SERVER / CLIENT spans automatically. They are
 *   implemented with the public `ServerInterceptingCall` / `InterceptingCall`
 *   extension points of `@grpc/grpc-js` and are typed against its exported
 *   interceptor interfaces.
 *
 * NestJS gRPC servers built on grpc-js accept `.interceptors` in their server
 * options; pass `grpcServerInterceptors(obs)` there.
 */

import { InterceptingCall, Metadata, ServerInterceptingCall } from '@grpc/grpc-js'
import type { Interceptor, Requester, Responder, ServerInterceptor, StatusObject } from '@grpc/grpc-js'
import { SpanKind, SpanStatusCode, context, trace, type Attributes, type Context, type Span } from '@opentelemetry/api'
import type { Observability } from '@vahidei/observability-core'
import { extract, inject, type TextMapCarrier } from '@vahidei/observability-core'

export const grpcInstrumentationScope = 'rcd/observability/grpc'

const PROPAGATION_KEYS = ['traceparent', 'tracestate', 'baggage']

export function metadataCarrier(metadata: Metadata): TextMapCarrier {
	return {
		get: (key) => {
			const value = metadata.get(key)
			if (value === undefined || value === null) {
				return undefined
			}
			return Array.isArray(value) ? String(value[value.length - 1]) : String(value)
		},
		set: (key, value) => {
			metadata.set(key, value)
		},
		keys: () => {
			const out: string[] = []
			for (const key of PROPAGATION_KEYS) {
				const value = metadata.get(key)
				if (value !== undefined && value !== null) {
					out.push(key)
				}
			}
			return out
		},
	}
}

/** Injects the trace context into gRPC metadata headers. */
export function injectMetadata(ctx: Context, metadata: Metadata, obs: Observability): void {
	inject(ctx, metadataCarrier(metadata), obs.propagator())
}

/** Extracts the trace context from gRPC metadata headers. */
export function extractMetadata(ctx: Context, metadata: Metadata, obs: Observability): Context {
	return extract(ctx, metadataCarrier(metadata), obs.propagator())
}

export interface GrpcStartedSpan {
	ctx: Context
	span: Span
}

function grpcAttributes(method: string): Attributes {
	return {
		'rpc.system': 'grpc',
		'rpc.method': method,
	}
}

export function startGrpcServerSpan(metadata: Metadata, obs: Observability, method: string): GrpcStartedSpan {
	const parent = extractMetadata(context.active(), metadata, obs)
	const span = obs
		.tracer(grpcInstrumentationScope)
		.startSpan(method, { kind: SpanKind.SERVER, attributes: grpcAttributes(method) }, parent)
	return { ctx: trace.setSpan(parent, span), span }
}

export function startGrpcClientSpan(obs: Observability, method: string): GrpcStartedSpan {
	const parent = context.active()
	const span = obs
		.tracer(grpcInstrumentationScope)
		.startSpan(method, { kind: SpanKind.CLIENT, attributes: grpcAttributes(method) }, parent)
	return { ctx: trace.setSpan(parent, span), span }
}

export function endGrpcSpan(span: Span, error?: unknown): void {
	if (error !== undefined && error !== null) {
		span.recordException(error instanceof Error ? error : new Error(String(error)))
		span.setStatus({ code: SpanStatusCode.ERROR })
	}
	span.end()
}

/** Interceptor factory for grpc-js server options. */
export function grpcServerInterceptors(obs: Observability): ServerInterceptor[] {
	return [
		(methodDescriptor, nextCall) => {
			const state: { span?: Span } = {}
			const responder: Responder = {
				start: (next) => {
					next({
						onReceiveMetadata: (metadata, nextMetadata) => {
							const started = startGrpcServerSpan(metadata, obs, methodDescriptor.path)
							state.span = started.span
							nextMetadata(metadata)
						},
						onReceiveMessage: (message, nextMessage) => {
							nextMessage(message)
						},
						onReceiveHalfClose: (nextHalfClose) => {
							nextHalfClose()
						},
						onCancel: () => {
							if (state.span !== undefined) {
								state.span.end()
								state.span = undefined
							}
						},
					})
				},
				sendStatus: (status, nextStatus) => {
					finishStatusSpan(state, status)
					nextStatus(status)
				},
			}
			return new ServerInterceptingCall(nextCall, responder)
		},
	]
}

/** Interceptor factory for grpc-js client/transport options. */
export function grpcClientInterceptors(obs: Observability): Interceptor[] {
	return [
		(options, nextCall) => {
			const state: { span?: Span } = {}
			const requester: Requester = {
				start: (metadata, listener, nextStart) => {
					const started = startGrpcClientSpan(obs, options.method_definition.path)
					state.span = started.span
					injectMetadata(context.active(), metadata, obs)
					nextStart(metadata, {
						...listener,
						onReceiveStatus: (status: StatusObject) => {
							finishStatusSpan(state, status)
							listener.onReceiveStatus?.(status)
						},
					})
				},
			}
			return new InterceptingCall(nextCall(options), requester)
		},
	]
}

function finishStatusSpan(state: { span?: Span }, status: unknown): void {
	if (state.span === undefined) {
		return
	}
	const code = typeof status === 'object' && status !== null ? (status as { code?: unknown }).code : undefined
	if (code !== undefined && Number(code) !== 0) {
		state.span.setStatus({ code: SpanStatusCode.ERROR })
	}
	state.span.end()
	state.span = undefined
}