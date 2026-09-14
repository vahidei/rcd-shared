/**
 * NestJS module for observability.
 *
 * Usage:
 * ```ts
 * // main.ts
 * @Module({
 *   imports: [ObservabilityModule.forRoot()],
 * })
 * export class AppModule {}
 * ```
 *
 * The module provides:
 * - `ObservabilityService` (the core instance + global provider registration),
 * - a global HTTP interceptor that extracts/injects W3C trace headers and
 *   creates a SERVER span per request.
 */

import { DynamicModule, Module } from '@nestjs/common'
import { APP_INTERCEPTOR } from '@nestjs/core'
import { ObservabilityHttpInterceptor } from './http.interceptor.js'
import {
	ObservabilityModuleOptions,
	ObservabilityModuleOptionsToken,
	OBSERVABILITY_DEFAULT_OPTIONS,
} from './observability-options.js'
import { ObservabilityService } from './observability.service.js'

@Module({
	providers: [
		ObservabilityService,
		{ provide: ObservabilityModuleOptionsToken, useValue: OBSERVABILITY_DEFAULT_OPTIONS },
		{ provide: APP_INTERCEPTOR, useClass: ObservabilityHttpInterceptor },
	],
	exports: [ObservabilityService],
})
export class ObservabilityModule {
	static forRoot(options: ObservabilityModuleOptions = {}): DynamicModule {
		return {
			module: ObservabilityModule,
			global: true,
			providers: [
				{
					provide: ObservabilityModuleOptionsToken,
					useValue: { ...OBSERVABILITY_DEFAULT_OPTIONS, ...options },
				},
			],
		}
	}
}