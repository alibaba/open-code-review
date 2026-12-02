// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import type { Context } from '@deepseek-ai/cordis'
import type {} from '@deepseek-ai/dsh-commands'
import type {} from '@deepseek-ai/dsh-working-directory'
import { probeOcr } from './health.js'

export const name = 'open-code-review-commands'
export const inject = ['commands', 'subprocess', 'workingDirectory']

export function apply(ctx: Context): void {
  ctx.commands.register({
    name: 'ocr-health',
    description: 'Check that the ocr (Open Code Review) CLI is installed and runnable',
    handler: async ({ agent, rawInput, signal }) => {
      if (rawInput.trim().length > 0) {
        return { kind: 'error', text: '/ocr-health takes no arguments.' }
      }
      let cwd: string
      try {
        cwd = await ctx.workingDirectory.ensure(agent, signal)
      } catch (error) {
        return { kind: 'error', text: `Could not resolve this session's working directory: ${describe(error)}` }
      }
      const health = await probeOcr({ subprocess: ctx.subprocess, cwd, signal })
      return { kind: health.status === 'ok' ? 'success' : 'error', text: health.detail }
    },
  })
}

function describe(error: unknown): string {
  return error instanceof Error ? error.message : String(error)
}
