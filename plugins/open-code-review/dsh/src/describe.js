// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

/** @param {unknown} error */
export function describeError(error) {
  return error instanceof Error ? error.message : String(error)
}

/**
 * Keep at most the last `limit` UTF-16 code units of the trimmed text. A cut
 * that lands on a low surrogate moves one unit right, so it never leaves an
 * unpaired half.
 * @param {string | undefined} text
 * @param {number} limit
 */
export function tailChars(text, limit) {
  const s = String(text || '').trim()
  if (s.length <= limit) return s
  let start = s.length - limit
  const code = s.charCodeAt(start)
  if (code >= 0xdc00 && code <= 0xdfff) start += 1
  return s.slice(start)
}
