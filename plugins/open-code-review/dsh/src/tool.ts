// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import type { Context } from '@deepseek-ai/cordis'
import type {} from '@deepseek-ai/dsh-working-directory'
import { defineTool } from '@deepseek-ai/dsh-tools'
import { describeError } from './describe.js'
import { probeOcr } from './health.js'

export const name = 'open-code-review-tools'
export const inject = ['tools', 'subprocess', 'workingDirectory']

export function apply(ctx: Context): void {
  ctx.tools.register(defineTool({
    name: 'ocr_health',
    description:
      'Report whether the ocr (Open Code Review) CLI is installed and runnable, and which version it reports. Run this before the first OCR review in a session; a missing CLI or an unusable installation is reported as a diagnosis, not a thrown failure.',
    parameters: {},
    output: {
      schema: {
        type: 'object',
        additionalProperties: false,
        properties: {
          status: {
            type: 'string',
            required: true,
            description: 'ok when the CLI ran, unavailable when it is not installed, error when it failed.',
          },
          executable: {
            type: 'string',
            required: true,
            description: 'Absolute path of the resolved CLI, empty when resolution failed.',
          },
          version: {
            type: 'string',
            required: true,
            description: 'Version reported by the CLI, empty when unavailable or unrecognized.',
          },
          detail: {
            type: 'string',
            required: true,
            description: 'One-line diagnosis with the next step when the CLI is missing or broken.',
          },
        },
      },
      render: (_args, value) => [{ type: 'text', text: value.detail }],
    },
    async execute(_args, exec) {
      const agent = exec.agent
      if (agent === undefined) {
        throw new Error('ocr_health needs a session: no agent was supplied to the tool call')
      }
      let cwd: string
      try {
        cwd = await ctx.workingDirectory.ensure(agent, exec.signal)
      } catch (error) {
        // Cancellation is the caller's decision, not a health finding.
        exec.signal.throwIfAborted()
        return {
          status: 'error',
          executable: '',
          version: '',
          detail: `Could not resolve this session's working directory: ${describeError(error)}`,
        }
      }
      return probeOcr({ subprocess: ctx.subprocess, cwd, signal: exec.signal })
    },
  }))
}
