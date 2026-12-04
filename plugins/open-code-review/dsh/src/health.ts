// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import type { SubprocessRuntime } from '@deepseek-ai/dsh-subprocess'

export type OcrHealthStatus = 'ok' | 'unavailable' | 'error'

export interface OcrHealth {
  status: OcrHealthStatus
  executable: string
  version: string
  detail: string
}

const INSTALL_HINT =
  'Install it with `npm install -g @alibaba-group/open-code-review`, then configure a model with `ocr config provider` and `ocr config model`.'

// `ocr --version` prints "open-code-review <version> [(<commit>)] <os>/<arch>"
// followed by the build date and project URL on later lines.
const VERSION_PATTERN = /^open-code-review\s+(\S+)/m

const OUTPUT_LIMIT_BYTES = 64 * 1024
const VERSION_TIMEOUT_MS = 10_000
const TERMINATION_GRACE_MS = 3_000
const DIAGNOSTIC_TAIL_CHARS = 400

export function parseOcrVersion(stdout: string): string {
  return VERSION_PATTERN.exec(stdout)?.[1] ?? ''
}

export interface ProbeOptions {
  subprocess: SubprocessRuntime
  cwd: string
  signal: AbortSignal
  executable?: string
  timeoutMs?: number
}

export async function probeOcr(options: ProbeOptions): Promise<OcrHealth> {
  const command = options.executable ?? 'ocr'
  const { subprocess, signal } = options

  let executable: string
  try {
    executable = await subprocess.resolveExecutable(command, undefined, signal)
  } catch {
    signal.throwIfAborted()
    return {
      status: 'unavailable',
      executable: '',
      version: '',
      detail: `The \`${command}\` CLI was not found or cannot be executed. ${INSTALL_HINT}`,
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
          detail: `\`${command} --version\` exited with ${cause}. ${tail(stderr || stdout)}`.trimEnd(),
        }
      }
      const version = parseOcrVersion(stdout)
      return {
        status: 'ok',
        executable,
        version,
        detail: version === ''
          ? `The \`${command}\` CLI runs (${executable}) but reported no recognizable version.`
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
      detail: `\`${command} --version\` could not run: ${describe(error)}`,
    }
  }
}

function tail(text: string): string {
  const trimmed = text.trim()
  return trimmed.length <= DIAGNOSTIC_TAIL_CHARS ? trimmed : `...${trimmed.slice(-DIAGNOSTIC_TAIL_CHARS)}`
}

function describe(error: unknown): string {
  return error instanceof Error ? error.message : String(error)
}
