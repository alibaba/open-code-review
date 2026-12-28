// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { describeError } from './describe.js'

/**
 * @typedef {object} OcrHealth
 * @property {'ok' | 'unavailable' | 'error'} status
 * @property {string} executable
 * @property {string} version
 * @property {string} detail
 */

const INSTALL_HINT =
  'Install it with `npm install -g @alibaba-group/open-code-review`.'

// `ocr --version` prints "open-code-review <version> [(<commit>)] <os>/<arch>"
// followed by the build date and project URL on later lines.
const VERSION_PATTERN = /^open-code-review[ \t]+(\S+)/m

const OUTPUT_LIMIT_BYTES = 64 * 1024
const VERSION_TIMEOUT_MS = 10_000
const TERMINATION_GRACE_MS = 3_000
const DIAGNOSTIC_TAIL_CHARS = 400

/** @param {string} stdout */
export function parseOcrVersion(stdout) {
  return VERSION_PATTERN.exec(stdout)?.[1] ?? ''
}

/**
 * @param {import('@deepseek-ai/cordis').Context} ctx
 * @param {import('@deepseek-ai/dsh-agent').Agent} agent
 * @param {AbortSignal} signal
 * @returns {Promise<OcrHealth>}
 */
export async function checkSessionHealth(ctx, agent, signal) {
  let cwd
  try {
    cwd = await ctx.workingDirectory.ensure(agent, signal)
  } catch (error) {
    signal.throwIfAborted()
    return {
      status: 'error',
      executable: '',
      version: '',
      detail: `Could not resolve this session's working directory: ${describeError(error)}`,
    }
  }
  return probeOcr({ subprocess: ctx.subprocess, cwd, signal })
}

/**
 * @param {object} options
 * @param {import('@deepseek-ai/dsh-subprocess').SubprocessRuntime} options.subprocess
 * @param {string} options.cwd
 * @param {AbortSignal} options.signal
 * @param {string} [options.executable]
 * @param {number} [options.timeoutMs]
 * @returns {Promise<OcrHealth>}
 */
export async function probeOcr(options) {
  const command = options.executable ?? 'ocr'
  const { subprocess, signal } = options

  let executable
  try {
    executable = await subprocess.resolveExecutable(command, undefined, signal)
  } catch (error) {
    signal.throwIfAborted()
    const missing = typeof error === 'object' && error !== null && 'code' in error &&
      error.code === 'SUBPROCESS_EXECUTABLE_NOT_FOUND'
    return {
      status: missing ? 'unavailable' : 'error',
      executable: '',
      version: '',
      detail: missing
        ? `The \`${command}\` CLI was not found on PATH. ${INSTALL_HINT}`
        : `Could not locate \`${command}\`: ${describeError(error)}`,
    }
  }

  const deadline = AbortSignal.timeout(options.timeoutMs ?? VERSION_TIMEOUT_MS)
  const combined = AbortSignal.any([signal, deadline])

  try {
    const handle = subprocess.spawn({
      argv: [executable, '--version'],
      cwd: options.cwd,
      stdio: {
        stdin: 'ignore',
        stdout: { maxBytes: OUTPUT_LIMIT_BYTES },
        stderr: { maxBytes: OUTPUT_LIMIT_BYTES },
      },
      graceMs: TERMINATION_GRACE_MS,
      signal: combined,
    })
    try {
      const outcome = await handle.done
      combined.throwIfAborted()
      const stdout = handle.collected.stdout?.readFrom(0).text ?? ''
      const stderr = handle.collected.stderr?.readFrom(0).text ?? ''
      if (outcome.exitCode !== 0) {
        const cause = outcome.exitCode === null ? `signal ${outcome.signal ?? 'unknown'}` : `code ${outcome.exitCode}`
        return {
          status: 'error',
          executable,
          version: '',
          detail: `\`${command} --version\` exited with ${cause}. ${tail(stderr.trim() || stdout)}`.trimEnd(),
        }
      }
      const version = parseOcrVersion(stdout)
      return {
        status: version === '' ? 'error' : 'ok',
        executable,
        version,
        detail: version === ''
          ? `Could not identify Open Code Review from \`${executable} --version\`. Check your PATH.`
          : `The \`${command}\` CLI is installed: version ${version}.`,
      }
    } finally {
      handle.terminate()
    }
  } catch (error) {
    signal.throwIfAborted()
    if (deadline.aborted) {
      return {
        status: 'error',
        executable,
        version: '',
        detail: `\`${command} --version\` did not finish within ${options.timeoutMs ?? VERSION_TIMEOUT_MS} ms.`,
      }
    }
    return {
      status: 'error',
      executable,
      version: '',
      detail: `\`${command} --version\` could not run: ${describeError(error)}`,
    }
  }
}

/** @param {string} text */
function tail(text) {
  const trimmed = text.trim()
  if (trimmed.length <= DIAGNOSTIC_TAIL_CHARS) return trimmed
  let start = trimmed.length - DIAGNOSTIC_TAIL_CHARS
  const code = trimmed.charCodeAt(start)
  // A UTF-16 cut can land on a low surrogate and leave an unpaired half.
  if (code >= 0xdc00 && code <= 0xdfff) start += 1
  return `...${trimmed.slice(start)}`
}
