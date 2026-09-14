/**
 * NestJS service that owns the core Observability instance.
 *
 * The telemetry instance is created lazily on first use (from the OTEL_*
 * environment, or from an explicitly provided Config) and released through
 * NestJS's onApplicationShutdown lifecycle hook. On creation it also registers
 * the global providers and the async-hooks context manager, unless
 * `registerGlobal: false` was configured.
 */

import { Inject, Injectable, Optional } from '@nestjs/common'
import { metrics, trace } from '@opentelemetry/api'
import { logs } from '@opentelemetry/api-logs'
import type { Meter, Tracer, TextMapPropagator } from '@opentelemetry/api'
import type { ObservabilityLogger } from '@vahidei/observability-core'
import {
	Observability,
	newObservability,
	newObservabilityFromEnv,
	registerContextManager,
} from '@vahidei/observability-core'
import {
	ObservabilityModuleOptions,
	ObservabilityModuleOptionsToken,
	OBSERVABILITY_DEFAULT_OPTIONS,
} from './observability-options.js'

@Injectable()
export class ObservabilityService {
	private _telemetry: Observability | undefined
	private _globalsRegistered = false

	constructor(
		@Inject(ObservabilityModuleOptionsToken) @Optional() private readonly options?: ObservabilityModuleOptions,
	) {}

	get telemetry(): Observability {
		if (this._telemetry === undefined) {
			const options = this.options ?? OBSERVABILITY_DEFAULT_OPTIONS
			this._telemetry = options.config !== undefined ? newObservability(options.config) : newObservabilityFromEnv()
			if (options.registerGlobal !== false) {
				this._registerGlobals()
			}
		}
		return this._telemetry
	}

	/** Underlying core instance (same as `telemetry`). */
	get observability(): Observability {
		return this.telemetry
	}

	tracer(name: string): Tracer {
		return this.telemetry.tracer(name)
	}

	meter(name: string): Meter {
		return this.telemetry.meter(name)
	}

	logger(): ObservabilityLogger {
		return this.telemetry.logger()
	}

	propagator(): TextMapPropagator {
		return this.telemetry.propagator()
	}

	async onApplicationShutdown(): Promise<void> {
		if (this._telemetry !== undefined) {
			await this._telemetry.shutdown()
		}
	}

	private _registerGlobals(): void {
		if (this._globalsRegistered || this._telemetry === undefined) {
			return
		}
		this._globalsRegistered = true
		registerContextManager()
		trace.setGlobalTracerProvider(this._telemetry.tracerProvider)
		metrics.setGlobalMeterProvider(this._telemetry.meterProvider)
		logs.setGlobalLoggerProvider(this._telemetry.loggerProvider)
	}
}