// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import assert from 'node:assert/strict'
import { test } from 'node:test'

import * as commandPlugin from '../dist/command.js'
import * as toolPlugin from '../dist/tool.js'

const VERSION_OUTPUT = 'open-code-review 1.14.6 darwin/arm64\n'

function reader(text) {
  return { readFrom: () => ({ text, nextOffset: text.length, lossy: false }) }
}

function fakeSubprocess(options = {}) {
  return {
    async resolveExecutable() {
      if (options.missing === true) throw new Error('SUBPROCESS_EXECUTABLE_NOT_FOUND')
      return '/usr/local/bin/ocr'
    },
    spawn() {
      return {
        collected: { stdout: reader(options.stdout ?? VERSION_OUTPUT), stderr: reader('') },
        done: Promise.resolve({ exitCode: options.exitCode ?? 0, signal: null }),
        terminate() {},
        waitForExit: async () => true,
      }
    },
  }
}

function fakeContext(options = {}) {
  const registered = { tools: [], commands: [] }
  return {
    registered,
    ctx: {
      tools: { register: (definition) => { registered.tools.push(definition) } },
      commands: { register: (definition) => { registered.commands.push(definition) } },
      subprocess: fakeSubprocess(options),
      workingDirectory: {
        ensure: async (_agent, signal) => {
          signal?.throwIfAborted()
          if (options.ensureError !== undefined) throw options.ensureError
          return '/repo'
        },
      },
    },
  }
}

test('the tool entry declares its services and registers ocr_health', () => {
  assert.equal(toolPlugin.name, 'open-code-review-tools')
  assert.deepEqual(toolPlugin.inject, ['tools', 'subprocess', 'workingDirectory'])

  const { ctx, registered } = fakeContext()
  toolPlugin.apply(ctx)

  assert.equal(registered.tools.length, 1)
  assert.equal(registered.tools[0].name, 'ocr_health')
})

test('ocr_health returns the canonical health value through the tool contract', async () => {
  const { ctx, registered } = fakeContext()
  toolPlugin.apply(ctx)
  const definition = registered.tools[0]
  const agent = { id: 'agent' }
  const signal = new AbortController().signal

  const value = await definition.execute({}, { agent, signal })

  assert.equal(value.status, 'ok')
  assert.equal(value.version, '1.14.6')
  assert.match(definition.output.render({}, value)[0].text, /version 1\.14\.6/)
})

test('ocr_health still reports a missing CLI without throwing', async () => {
  const { ctx, registered } = fakeContext({ missing: true })
  toolPlugin.apply(ctx)
  const definition = registered.tools[0]

  const value = await definition.execute({}, { agent: {}, signal: new AbortController().signal })

  assert.equal(value.status, 'unavailable')
  assert.match(value.detail, /npm install -g/)
})

test('ocr_health reports an unusable session directory without throwing', async () => {
  const { ctx, registered } = fakeContext({ ensureError: new Error('ENOENT: directory is gone') })
  toolPlugin.apply(ctx)
  const definition = registered.tools[0]

  const value = await definition.execute({}, { agent: {}, signal: new AbortController().signal })

  assert.equal(value.status, 'error')
  assert.match(value.detail, /working directory: ENOENT/)
})

test('ocr_health does not disguise cancellation as a health result', async () => {
  const { ctx, registered } = fakeContext({ ensureError: new Error('ENOENT: directory is gone') })
  toolPlugin.apply(ctx)
  const definition = registered.tools[0]

  await assert.rejects(
    definition.execute({}, { agent: {}, signal: AbortSignal.abort() }),
    (error) => error.name === 'AbortError',
  )
})

test('the command entry declares its services and registers ocr-health', () => {
  assert.equal(commandPlugin.name, 'open-code-review-commands')
  assert.deepEqual(commandPlugin.inject, ['commands', 'subprocess', 'workingDirectory'])

  const { ctx, registered } = fakeContext()
  commandPlugin.apply(ctx)

  assert.equal(registered.commands.length, 1)
  assert.equal(registered.commands[0].name, 'ocr-health')
})

test('the command reports the health detail as a settled result', async () => {
  const { ctx, registered } = fakeContext()
  commandPlugin.apply(ctx)
  const definition = registered.commands[0]

  const result = await definition.handler({ agent: {}, rawInput: '', signal: new AbortController().signal })

  assert.equal(result.kind, 'success')
  assert.match(result.text, /version 1\.14\.6/)
})

test('the command rejects arguments instead of ignoring them', async () => {
  const { ctx, registered } = fakeContext()
  commandPlugin.apply(ctx)
  const definition = registered.commands[0]

  const result = await definition.handler({ agent: {}, rawInput: ' --json', signal: new AbortController().signal })

  assert.equal(result.kind, 'error')
  assert.match(result.text, /takes no arguments/)
})
