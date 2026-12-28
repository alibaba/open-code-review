// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import assert from 'node:assert/strict'
import { test } from 'node:test'

import { SubprocessExecutableNotFoundError } from '@deepseek-ai/dsh-subprocess'
import { parseOcrVersion, probeOcr } from '../src/health.js'
import { REAL_VERSION_OUTPUT, fakeSubprocess } from './helpers.mjs'

const baseOptions = {
  cwd: '/repo',
  signal: new AbortController().signal,
}

test('parses the version from real ocr output', () => {
  assert.equal(parseOcrVersion(REAL_VERSION_OUTPUT), '1.14.6')
  assert.equal(parseOcrVersion('open-code-review dev darwin/arm64\n'), 'dev')
  assert.equal(parseOcrVersion('open-code-review\nbuilt at: 2026-12-01'), '')
})

test('reports ok with the resolved executable and version', async () => {
  const subprocess = fakeSubprocess()
  const health = await probeOcr({ ...baseOptions, subprocess, executable: 'ocr' })

  assert.equal(health.status, 'ok')
  assert.equal(health.version, '1.14.6')
  assert.equal(health.executable, '/usr/local/bin/ocr')
  assert.match(health.detail, /version 1\.14\.6/)
  assert.equal(subprocess.calls.spawn[0].argv[0], '/usr/local/bin/ocr')
  assert.deepEqual(subprocess.calls.spawn[0].argv.slice(1), ['--version'])
  assert.equal(subprocess.calls.spawn[0].cwd, '/repo')
  assert.equal(subprocess.calls.terminated, true)
})

test('reports unavailable when the executable cannot be resolved', async () => {
  const subprocess = fakeSubprocess({ resolveError: new SubprocessExecutableNotFoundError('no such command') })
  const health = await probeOcr({ ...baseOptions, subprocess })

  assert.equal(health.status, 'unavailable')
  assert.equal(health.executable, '')
  assert.match(health.detail, /was not found/)
  assert.match(health.detail, /npm install -g @alibaba-group\/open-code-review/)
  assert.equal(subprocess.calls.spawn.length, 0)
})

test('keeps the diagnostic when the resolver itself fails', async () => {
  const subprocess = fakeSubprocess({ resolveError: new Error('provider disconnected') })
  const health = await probeOcr({ ...baseOptions, subprocess })

  assert.equal(health.status, 'error')
  assert.match(health.detail, /provider disconnected/)
  assert.doesNotMatch(health.detail, /npm install/)
  assert.equal(subprocess.calls.spawn.length, 0)
})

test('reports an error with the diagnostic tail on a non-zero exit', async () => {
  const subprocess = fakeSubprocess({ exitCode: 2, stderr: 'unknown flag: --version\n' })
  const health = await probeOcr({ ...baseOptions, subprocess })

  assert.equal(health.status, 'error')
  assert.match(health.detail, /exited with code 2/)
  assert.match(health.detail, /unknown flag: --version/)
})

test('keeps a truncated diagnostic tail on a UTF-16 boundary', async () => {
  const rocket = '\uD83D\uDE80'
  const subprocess = fakeSubprocess({ exitCode: 2, stderr: rocket + 'x'.repeat(399) })
  const health = await probeOcr({ ...baseOptions, subprocess })
  const marker = health.detail.lastIndexOf('...')
  assert.equal(health.status, 'error')
  assert.ok(marker >= 0, 'truncation must be announced')
  const payload = health.detail.slice(marker + 3)

  assert.equal(payload.startsWith('\uDE80'), false, 'truncation must not keep an isolated low surrogate')
  assert.equal(payload.startsWith('x'), true)
  assert.equal(payload.length, 399)
})

test('keeps a surrogate pair when the diagnostic cut lands on the high half', async () => {
  const rocket = '\uD83D\uDE80'
  const subprocess = fakeSubprocess({ exitCode: 2, stderr: 'x' + rocket + 'y'.repeat(398) })
  const health = await probeOcr({ ...baseOptions, subprocess })
  const marker = health.detail.lastIndexOf('...')
  assert.ok(marker >= 0, 'truncation must be announced')
  const payload = health.detail.slice(marker + 3)

  assert.equal(payload.startsWith(rocket), true, 'a cut on a high surrogate must keep the pair')
  assert.equal(payload.length, 400)
})

test('keeps a short diagnostic that already contains a surrogate pair', async () => {
  const rocket = '\uD83D\uDE80'
  const subprocess = fakeSubprocess({ exitCode: 2, stderr: `failed ${rocket}` })
  const health = await probeOcr({ ...baseOptions, subprocess })
  assert.equal(health.detail.includes(rocket), true)
})

test('reports a signal exit independently of caller cancellation', async () => {
  const subprocess = fakeSubprocess({ exitCode: null, signal: 'SIGKILL' })
  const health = await probeOcr({ ...baseOptions, subprocess })
  assert.equal(health.status, 'error')
  assert.match(health.detail, /signal SIGKILL/)
})

test('keeps stdout diagnostics when stderr only contains whitespace', async () => {
  const subprocess = fakeSubprocess({ exitCode: 1, stderr: '\n', stdout: 'invalid installation' })
  const health = await probeOcr({ ...baseOptions, subprocess })
  assert.match(health.detail, /invalid installation/)
})

test('does not mistake a different ocr executable for Open Code Review', async () => {
  const subprocess = fakeSubprocess({ stdout: 'something else entirely\n' })
  const health = await probeOcr({ ...baseOptions, subprocess })

  assert.equal(health.status, 'error')
  assert.equal(health.version, '')
  assert.match(health.detail, /Could not identify Open Code Review/)
  assert.ok(health.detail.includes(health.executable))
})

test('reports a timeout instead of hanging', async () => {
  const subprocess = fakeSubprocess({ hang: true })
  const health = await probeOcr({ ...baseOptions, subprocess, timeoutMs: 20 })

  assert.equal(health.status, 'error')
  assert.match(health.detail, /did not finish within 20 ms/)
})

test('propagates cancellation while the child is running', async () => {
  const subprocess = fakeSubprocess({ hang: true })
  const controller = new AbortController()
  const result = probeOcr({ subprocess, cwd: '/repo', signal: controller.signal })
  setImmediate(() => controller.abort())
  await assert.rejects(result, { name: 'AbortError' })
  assert.equal(subprocess.calls.terminated, true)
})

test('propagates cancellation before spawn', async () => {
  const subprocess = fakeSubprocess()
  await assert.rejects(
    probeOcr({ subprocess, cwd: '/repo', signal: AbortSignal.abort() }),
    (error) => error.name === 'AbortError',
  )
})

test('reports an error when the spawn itself fails', async () => {
  const subprocess = fakeSubprocess({ spawnError: new Error('EPERM: spawn not permitted') })
  const health = await probeOcr({ ...baseOptions, subprocess })

  assert.equal(health.status, 'error')
  assert.match(health.detail, /could not run: EPERM/)
})
