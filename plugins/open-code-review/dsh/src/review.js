// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { parseArgs } from 'node:util'
import { describeError } from './describe.js'

/** @typedef {{commit?: string, from?: string, to?: string, preview?: boolean, background?: string, backgroundFile?: string, analysis?: boolean, exclude?: string}} ReviewOptions */

/** @param {string} input */
function splitArgs(input) {
  const args = []
  let quote = ''
  let word
  for (const char of input) {
    if (!quote && /\s/.test(char)) {
      if (word !== undefined) args.push(word)
      word = undefined
      continue
    }
    word ??= ''
    if (char === quote) quote = ''
    else if (!quote && (char === '"' || char === "'")) quote = char
    else word += char
  }
  if (quote) throw new Error('Unclosed quote.')
  if (word !== undefined) args.push(word)
  return args
}

/** @param {string} input */
function commandOptions(input) {
  const ref = /** @type {const} */ ({ type: 'string' })
  const flag = /** @type {const} */ ({ type: 'boolean' })
  const { 'background-file': backgroundFile, ...values } = parseArgs({
    args: splitArgs(input),
    options: {
      commit: ref, from: ref, to: ref, exclude: ref, background: ref,
      'background-file': ref, preview: flag, analysis: flag,
    },
  }).values
  return backgroundFile === undefined ? values : { ...values, backgroundFile }
}

/** @param {ReviewOptions} options */
function reviewArgs(options) {
  const { commit, from, to } = options
  if ((from === undefined && to !== undefined) || (commit !== undefined && from !== undefined)) {
    throw new Error('Use --commit alone or --from with an optional --to.')
  }
  if (options.preview && options.analysis) throw new Error('Choose either --preview or --analysis.')
  if (options.background !== undefined && options.backgroundFile !== undefined) {
    throw new Error('Choose either --background or --background-file.')
  }
  const args = ['review', '--audience', 'agent', '--format', 'json']
  if (options.preview) args.push('--preview')
  if (options.analysis) args.push('--analysis')
  for (const key of /** @type {const} */ (['commit', 'from', 'to', 'background', 'backgroundFile', 'exclude'])) {
    const value = options[key]
    if (value === undefined) continue
    if (!value.trim()) throw new Error('--' + key + ' needs a value.')
    const flag = key === 'backgroundFile' ? 'background-file' : key
    args.push('--' + flag + '=' + value)
  }
  return args
}

/** @param {string} stdout @param {boolean} preview */
function readReport(stdout, preview) {
  const report = JSON.parse(stdout)
  if (preview) {
    if (!Number.isInteger(report?.reviewable_count)) throw new Error('Invalid OCR preview.')
    const lines = [report.reviewable_count + ' file(s) selected for review']
    for (const file of report.files ?? []) {
      lines.push(file.will_review ? file.path : file.path + ' (excluded: ' + file.exclude_reason + ')')
    }
    return { status: 'preview', preview: report, detail: lines.join('\n') }
  }
  const { manifest, comments, status, warnings, session_id, message, summary } = report
  if (typeof status !== 'string' || !(comments === null || Array.isArray(comments))) {
    throw new Error('Invalid OCR review report.')
  }
  const state = manifest?.terminal_state
  const known = !manifest || (manifest.schema_version === 'ocr.run-manifest/v1' &&
    ['complete', 'skipped', 'partial', 'failed'].includes(state))
  const outcome = known ? (report.review_status ?? state ?? status) : 'unknown'
  const lines = ['OCR review: ' + outcome, message]
  if (state && state !== outcome) lines.push('Manifest: ' + state)
  if (session_id) lines.push('Session: ' + session_id)
  if (summary?.files_reviewed !== undefined) lines.push('Files reviewed: ' + summary.files_reviewed)
  for (const warning of warnings ?? []) lines.push(warning.message ?? JSON.stringify(warning))
  for (const item of comments ?? []) {
    lines.push(item.path + ':' + item.start_line + ' [' + (item.severity || 'finding') + '] ' + item.content)
  }
  if (manifest?.coverage?.selected) {
    const { selected, completed, reused, failed, waived } = manifest.coverage
    lines.push('Coverage: ' + ((completed?.length ?? 0) + (reused?.length ?? 0)) +
      '/' + selected.length + ' covered, ' + (failed?.length ?? 0) + ' failed' +
      (waived?.length ? ', ' + waived.length + ' waived' : ''))
  }
  const analysisStatus = report.analysis_meta?.execution_status
  const analysisDeclaredCompletion = report.analysis_meta?.declared_completion
  if (analysisStatus) lines.push('Analysis: ' + analysisStatus)
  if (analysisDeclaredCompletion === 'partial') {
    lines.push('Investigation incomplete (model self-assessment).')
  }
  if (report.analysis) lines.push(report.analysis)
  return {
    status: outcome, detail: lines.filter(Boolean).join('\n'),
    reviewStatus: outcome, findings: comments ?? [], warnings: warnings ?? [],
    ...(session_id && { sessionId: session_id }),
    ...(state && { terminalState: state }),
    ...(manifest?.coverage && { coverage: manifest.coverage }),
    ...(analysisDeclaredCompletion && { analysisDeclaredCompletion }),
    ...(analysisStatus && { analysisStatus, analysis: report.analysis ?? '' }),
  }
}

/**
 * @param {import('@deepseek-ai/cordis').Context} ctx
 * @param {import('@deepseek-ai/dsh-agent').Agent} agent
 * @param {AbortSignal} signal
 * @param {ReviewOptions | string} input
 */
export async function review(ctx, agent, signal, input, timeoutMs = 30 * 60_000) {
  const unload = new AbortController()
  const dispose = ctx.fiber.effect(() => () => unload.abort())
  const run = AbortSignal.any([signal, unload.signal, AbortSignal.timeout(timeoutMs)])
  try {
    const options = typeof input === 'string' ? commandOptions(input) : input
    const args = reviewArgs(options)
    const cwd = await ctx.workingDirectory.ensure(agent, run)
    const executable = await ctx.subprocess.resolveExecutable('ocr', undefined, run)
    run.throwIfAborted()
    const child = ctx.subprocess.spawn({
      argv: [executable, ...args, '--repo', cwd],
      cwd, signal: run, graceMs: 3000,
      stdio: { stdin: 'ignore', stdout: { maxBytes: 8 * 1024 * 1024 }, stderr: { maxBytes: 65536 } },
    })
    try {
      const outcome = await child.done
      run.throwIfAborted()
      const output = child.collected.stdout?.readFrom(0)
      if (output?.lossy) throw new Error('OCR report exceeded 8 MiB.')
      const stderr = tailChars(child.collected.stderr?.readFrom(0).text, 500)
      if (!output?.text.trim()) throw new Error(stderr || 'OCR returned no report.')
      const result = readReport(output.text, !!options.preview)
      if (outcome.exitCode !== 0) {
        return { ...result, status: 'failed', detail: ['OCR failed.', stderr, result.detail].filter(Boolean).join('\n') }
      }
      return result
    } finally {
      child.terminate()
      await child.waitForExit(AbortSignal.timeout(5000))
    }
  } catch (error) {
    signal.throwIfAborted()
    unload.signal.throwIfAborted()
    if (error instanceof Error && 'code' in error && error.code === 'SUBPROCESS_EXECUTABLE_NOT_FOUND') {
      return { status: 'error', detail: 'OCR was not found on PATH. Run /ocr-health for installation help.' }
    }
    return { status: 'error', detail: run.aborted ? 'OCR review timed out.' : describeError(error) }
  } finally {
    await dispose()
  }
}

/** @param {string | undefined} text @param {number} limit */
function tailChars(text, limit) {
  const s = String(text || '').trim()
  if (s.length <= limit) return s
  let start = s.length - limit
  const code = s.charCodeAt(start)
  // A UTF-16 cut can land on a low surrogate and leave an unpaired half.
  if (code >= 0xdc00 && code <= 0xdfff) start += 1
  return s.slice(start)
}
