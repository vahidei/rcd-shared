/**
 * Context manager registration.
 *
 * The @opentelemetry/api ships with a NoopContextManager by default. Without
 * a real context manager, spans created inside `context.with(...)` are not
 * visible to child spans that "leak" across awaits. Registering the
 * AsyncLocalStorage context manager (once per process) makes `context.with`
 * span propagation work across async/await boundaries, which is a requirement
 * for NestJS HTTP/gRPC request handling.
 *
 * This is the equivalent of what Node tracer providers do for us, kept
 * explicit so it is under our control. Providers themselves are NOT installed
 * globally (mirrors go/observability design rules).
 */

import { context } from '@opentelemetry/api'
import { AsyncLocalStorageContextManager } from '@opentelemetry/context-async-hooks'

let installed: AsyncLocalStorageContextManager | undefined

/**
 * Installs the AsyncLocalStorage context manager as the global OpenTelemetry
 * context manager. Idempotent. Returns true if the context manager is active
 * after the call.
 */
export function registerContextManager(): boolean {
	if (installed !== undefined) {
		return true
	}

	if (typeof AsyncLocalStorageContextManager !== 'function') {
		return false
	}

	const manager = new AsyncLocalStorageContextManager()

	try {
		manager.enable()

		if (!context.setGlobalContextManager(manager)) {
			manager.disable()
			return false
		}

		installed = manager
		return true
	} catch {
		try {
			manager.disable()
		} catch {
			// ignore cleanup error
		}

		return false
	}
}

/**
 * Removes the context manager installed by {@link registerContextManager}.
 * Only affects the manager this package installed.
 */
export function unregisterContextManager(): void {
	if (installed === undefined) {
		return
	}

	installed.disable()
	installed = undefined
}