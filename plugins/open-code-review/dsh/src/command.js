// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { review } from './review.js'
import { checkSessionHealth } from './health.js'

export const name = 'open-code-review-commands'
export const inject = ['commands', 'subprocess', 'workingDirectory']

/** @param {import('@deepseek-ai/cordis').Context} ctx */
export function apply(ctx) {
  ctx.commands.register({
    name: 'ocr-health',
    description: 'Check that the ocr (Open Code Review) CLI is installed and runnable',
    handler: async ({ agent, rawInput, signal }) => {
      if (rawInput.trim().length > 0) {
        return { kind: 'error', text: '/ocr-health takes no arguments.' }
      }
      const health = await checkSessionHealth(ctx, agent, signal)
      return { kind: health.status === 'ok' ? 'success' : 'error', text: health.detail }
    },
  })
  ctx.commands.register({
    name: 'ocr-review',
    description: 'Review session changes with OCR. Use --preview to inspect scope.',
    handler: async ({ agent, rawInput, signal }) => {
      const result = await review(ctx, agent, signal, rawInput)
      const success = ['preview', 'complete', 'success', 'completed_with_warnings', 'skipped'].includes(result.status)
      return { kind: success ? 'success' : 'error', text: result.detail }
    },
  })
}
