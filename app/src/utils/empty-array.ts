/**
 * Stable fallback for absent query data (`const { data = EMPTY_ARRAY } = …`).
 * An inline `= []` is a new reference every render, which defeats memoization
 * and can drive render-time state syncs into a loop. Shared — never mutate it.
 */
export const EMPTY_ARRAY: never[] = [];
