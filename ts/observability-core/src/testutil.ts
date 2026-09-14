/**
 * Test helpers. Mirror of go/observability/testutil/carriers.go
 */

import type { TextMapCarrier } from './propagation.js'

/** In-memory TextMapCarrier for tests and Kafka/HTTP carrier adaptation. */
export class MapCarrier implements TextMapCarrier {
	private readonly values = new Map<string, string>()

	get(key: string): string | undefined {
		return this.values.get(key)
	}

	set(key: string, value: string): void {
		this.values.set(key, value)
	}

	keys(): string[] {
		return [...this.values.keys()]
	}
}