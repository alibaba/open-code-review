// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { defineTool } from '@deepseek-ai/dsh-tools'
import { review } from './review.js'
import { checkSessionHealth } from './health.js'

export const name = 'open-code-review-tools'
export const inject = ['tools', 'subprocess', 'workingDirectory']

/** @param {import('@deepseek-ai/cordis').Context} ctx */
export function apply(ctx) {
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
            description: 'ok for a recognized Open Code Review version, unavailable if not found on PATH, error otherwise.',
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
      return checkSessionHealth(ctx, agent, exec.signal)
    },
  }))
  ctx.tools.register(defineTool({
    name: 'ocr_review',
    description: 'Run OCR in this session. Defaults to workspace changes. Use commit or from with an optional to (defaults to HEAD).',
    parameters: {
      commit: { type: 'string', description: 'Single commit to review.' },
      from: { type: 'string', description: 'Base revision.' },
      to: { type: 'string', description: 'Head revision.' },
      background: { type: 'string', description: 'Context for the reviewer.' },
      backgroundFile: { type: 'string', description: 'Repository-relative context file, instead of background.' },
      analysis: { type: 'boolean', description: 'Include behavior analysis. Incompatible with preview.' },
      exclude: { type: 'string', description: 'OCR exclusion patterns.' },
      preview: { type: 'boolean', description: 'List the review scope without calling a model.' },
    },
    output: {
      schema: {
        type: 'object',
        additionalProperties: false,
        properties: {
          status: { type: 'string', required: true, description: 'Review outcome or preview.' },
          detail: { type: 'string', required: true, description: 'OCR report or diagnostic.' },
          reviewStatus: { type: 'string' },
          sessionId: { type: 'string' },
          terminalState: { type: 'string' },
          coverage: { type: 'object', additionalProperties: true },
          findings: { type: 'array' },
          warnings: { type: 'array' },
          analysisDeclaredCompletion: { type: 'string', description: "The model's assessment of investigation completeness." },
          analysisStatus: { type: 'string' },
          analysis: { type: 'string' },
          preview: { type: 'object', additionalProperties: true },
        },
      },
      render: (_args, value) => [{ type: 'text', text: value.detail }],
    },
    async execute(args, { agent, signal }) {
      if (!agent) throw new Error('ocr_review needs a session.')
      return review(ctx, agent, signal, args)
    },
  }))
}
