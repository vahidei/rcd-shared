/**
 * Options for the NestJS observability module.
 */

import type { Config } from '@vahidei/observability-core'

export interface ObservabilityModuleOptions {
	/**
	 * Explicit config. When omitted, `newObservabilityFromEnv()` is used
	 * (reads the OTEL_* environment variables, see the core package).
	 */
	config?: Config
	/**
	 * Register the global providers and the async-hooks context manager so
	 * that OTel-based instrumentations in the application can pick them up.
	 * Defaults to true.
	 */
	registerGlobal?: boolean
}

export const OBSERVABILITY_DEFAULT_OPTIONS: ObservabilityModuleOptions = { registerGlobal: true }

/** Injection token that carries the resolved module options. */
export const ObservabilityModuleOptionsToken: unique symbol = Symbol('observability_module_options')