// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import assert from 'node:assert/strict'
import { test } from 'node:test'

import { parseOcrVersion, probeOcr } from '../dist/health.js'

const REAL_OUTPUT = [
  'open-code-review 1.14.6 (a1b2c3d) darwin/arm64',
  'built at: 2026-11-20T08:00:00Z',
  'https://github.com/alibaba/open-code-review',
  '',
].join('\n')

function reader(text) {
  return { readFrom: () => ({ text, nextOffset: text.length, lossy: false }) }
}

function fakeSubprocess(options = {}) {
  const calls = { resolve: [], spawn: [] }
  return {
    calls,
    async resolveExecutable(command, env, signal) {
      calls.resolve.push({ command, env, signal })
      if (options.resolveError !== undefined) throw options.resolveError
      return `/usr/local/bin/${command}`
    },
    spawn(spec) {
      calls.spawn.push(spec)
      spec.signal.throwIfAborted()
      if (options.spawnError !== undefined) throw options.spawnError
      const done = options.hang === true
        ? new Promise((resolve, reject) => {
          // A real child keeps Node alive while AbortSignal.timeout alone does not.
          const timer = setTimeout(() => reject(new Error('Child was never stopped')), 1000)
          spec.signal.addEventListener('abort', () => {
            clearTimeout(timer)
            resolve({ exitCode: null, signal: 'SIGTERM' })
          }, { once: true })
        })
        : Promise.resolve({ exitCode: options.exitCode ?? 0, signal: null })
      return {
        collected: {
          stdout: reader(options.stdout ?? REAL_OUTPUT),
          stderr: reader(options.stderr ?? ''),
        },
        done,
        terminate() { calls.terminated = true },
        waitForExit: async () => true,
      }
    },
  }
}

const baseOptions = {
  cwd: '/repo',
  signal: new AbortController().signal,
}

test('parses the version from real ocr output', () => {
  assert.equal(parseOcrVersion(REAL_OUTPUT), '1.14.6')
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
  const subprocess = fakeSubprocess({ resolveError: new Error('SUBPROCESS_EXECUTABLE_NOT_FOUND') })
  const health = await probeOcr({ ...baseOptions, subprocess })

  assert.equal(health.status, 'unavailable')
  assert.equal(health.executable, '')
  assert.match(health.detail, /was not found/)
  assert.match(health.detail, /npm install -g @alibaba-group\/open-code-review/)
  assert.equal(subprocess.calls.spawn.length, 0)
})

test('reports an error with the diagnostic tail on a non-zero exit', async () => {
  const subprocess = fakeSubprocess({ exitCode: 2, stderr: 'unknown flag: --version\n' })
  const health = await probeOcr({ ...baseOptions, subprocess })

  assert.equal(health.status, 'error')
  assert.match(health.detail, /exited with code 2/)
  assert.match(health.detail, /unknown flag: --version/)
})

test('reports ok with an empty version when the output is unrecognized', async () => {
  const subprocess = fakeSubprocess({ stdout: 'something else entirely\n' })
  const health = await probeOcr({ ...baseOptions, subprocess })

  assert.equal(health.status, 'ok')
  assert.equal(health.version, '')
  assert.match(health.detail, /no recognizable version/)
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
