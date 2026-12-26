// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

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
}
