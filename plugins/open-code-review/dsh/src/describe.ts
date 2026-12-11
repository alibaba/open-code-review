// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

/**
 * Render a caught value as one line of user-facing diagnosis. `unknown` is the
 * honest type for a caught value, and non-`Error` throws are rare enough that a
 * flat string conversion keeps every call site readable.
 */
export function describeError(error: unknown): string {
  return error instanceof Error ? error.message : String(error)
}
