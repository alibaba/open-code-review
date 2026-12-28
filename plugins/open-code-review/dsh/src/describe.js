// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

/** @param {unknown} error */
export function describeError(error) {
  return error instanceof Error ? error.message : String(error)
}
