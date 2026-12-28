// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import assert from 'node:assert/strict'
import { test } from 'node:test'

import { SubprocessExecutableNotFoundError } from '@deepseek-ai/dsh-subprocess'
import * as commandPlugin from '@alibaba-group/dsh-open-code-review/command'
import * as toolPlugin from '@alibaba-group/dsh-open-code-review/tool'

import { review } from '../src/review.js'
import { fakeSubprocess } from './helpers.mjs'

function fakeContext(options = {}) {
  const registered = { tools: [], commands: [] }
  return {
    registered,
    ctx: {
      fiber: { effect: (setup) => setup() },
      tools: { register: (definition) => { registered.tools.push(definition) } },
      commands: { register: (definition) => { registered.commands.push(definition) } },
      subprocess: fakeSubprocess(options),
      workingDirectory: {
        ensure: async (agent, signal) => {
          signal?.throwIfAborted()
          if (options.ensureError !== undefined) throw options.ensureError
          return agent.cwd ?? '/repo'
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

  assert.equal(registered.tools.length, 2)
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
  const { ctx, registered } = fakeContext({ resolveError: new SubprocessExecutableNotFoundError('no such command') })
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

  assert.equal(registered.commands.length, 2)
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

test('the command propagates cancellation during directory resolution', async () => {
  const { ctx, registered } = fakeContext()
  commandPlugin.apply(ctx)
  await assert.rejects(
    registered.commands[0].handler({ agent: {}, rawInput: '', signal: AbortSignal.abort() }),
    { name: 'AbortError' },
  )
  assert.equal(ctx.subprocess.calls.spawn.length, 0)
})

test('the command rejects a different program named ocr', async () => {
  const { ctx, registered } = fakeContext({ stdout: 'other program 1.0' })
  commandPlugin.apply(ctx)
  const result = await registered.commands[0].handler({ agent: {}, rawInput: '', signal: new AbortController().signal })
  assert.equal(result.kind, 'error')
  assert.match(result.text, /Could not identify Open Code Review/)
})

test('both entries use the receiving session directory on each invocation', async () => {
  const { ctx, registered } = fakeContext()
  toolPlugin.apply(ctx)
  commandPlugin.apply(ctx)
  const signal = new AbortController().signal
  const first = { cwd: '/first' }
  const second = { cwd: '/second' }
  for (const agent of [first, second, first]) {
    await registered.tools[0].execute({}, { agent, signal })
    await registered.commands[0].handler({ agent, rawInput: '', signal })
  }
  assert.deepEqual(ctx.subprocess.calls.spawn.map(call => call.cwd), [
    '/first', '/first', '/second', '/second', '/first', '/first',
  ])
})

function reviewSession(options = {}) {
  const { ctx, registered } = fakeContext(options)
  toolPlugin.apply(ctx)
  commandPlugin.apply(ctx)
  const controller = new AbortController()
  const exec = { agent: { cwd: '/project' }, signal: controller.signal }
  return {
    controller, calls: ctx.subprocess.calls,
    tool: (args) => registered.tools.find(t => t.name === 'ocr_review').execute(args, exec),
    command: (rawInput) => registered.commands.find(c => c.name === 'ocr-review').handler({ ...exec, rawInput }),
  }
}

test('both review entries preview the same range in the session directory', async () => {
  const { command, tool, calls } = reviewSession({
    stdout: JSON.stringify({ reviewable_count: 1, files: [{ path: 'a.go', will_review: true }] }),
  })
  const result = await tool({ preview: true, from: 'main', to: 'HEAD' })
  assert.equal(result.status, 'preview')
  assert.match(result.detail, /a.go/)
  assert.deepEqual(await command('--from main --to HEAD --preview'), { kind: 'success', text: result.detail })
  assert.deepEqual(calls.spawn[0].argv, calls.spawn[1].argv)
  assert.deepEqual(calls.spawn[0].argv.slice(-5), ['--preview', '--from=main', '--to=HEAD', '--repo', '/project'])
})

test('rejects conflicting scopes and arbitrary CLI flags before launching OCR', async () => {
  const { command, tool, calls } = reviewSession()
  assert.equal((await tool({ to: 'main' })).status, 'error')
  assert.equal((await command('--commit HEAD --from a --to b')).kind, 'error')
  assert.equal((await command('--analysis --preview')).kind, 'error')
  assert.equal((await tool({ background: 'a', backgroundFile: 'b' })).status, 'error')
  assert.equal((await command('--repo /elsewhere')).kind, 'error')
  assert.equal(calls.spawn.length, 0)
})

test('reports manifest outcomes and preserves findings on nonzero exits', async () => {
  for (const state of ['complete', 'partial', 'skipped', 'failed', 'unknown']) {
    const stdout = JSON.stringify({
      status: 'success',
      manifest: { schema_version: state === 'unknown' ? 'v2' : 'ocr.run-manifest/v1', terminal_state: state },
      comments: [{ path: 'a.go', start_line: 7, severity: 'high', content: 'Check bounds' }],
    })
    const { tool, calls } = reviewSession({ stdout, exitCode: state === 'failed' ? 1 : 0 })
    const result = await tool({ commit: 'HEAD' })
    assert.equal(result.status, state)
    assert.equal(result.reviewStatus, state)
    assert.match(result.detail, /a.go:7 .*Check bounds/)
    assert.equal(calls.terminated, true)
  }
})

test('invalid or absent reports fail visibly', async () => {
  for (const stdout of ['', '{', '{}']) {
    assert.equal((await reviewSession({ stdout }).tool({})).status, 'error')
  }
})

test('keeps a truncated stderr tail on a UTF-16 boundary', async () => {
  const rocket = '\uD83D\uDE80'
  const result = await reviewSession({ stdout: '', stderr: rocket + 'x'.repeat(499) }).tool({})
  assert.equal(result.status, 'error')
  assert.equal(result.detail.startsWith('\uDE80'), false, 'truncation must not keep an isolated low surrogate')
  assert.equal(result.detail.startsWith('x'), true)
  assert.equal(result.detail.length, 499)
})

test('keeps a surrogate pair when the stderr cut lands on the high half', async () => {
  const rocket = '\uD83D\uDE80'
  const result = await reviewSession({ stdout: '', stderr: 'x' + rocket + 'y'.repeat(498) }).tool({})
  assert.equal(result.status, 'error')
  assert.equal(result.detail.startsWith(rocket), true, 'a cut on a high surrogate must keep the pair')
  assert.equal(result.detail.length, 500)
})

test('keeps a short stderr diagnostic that already contains a surrogate pair', async () => {
  const rocket = '\uD83D\uDE80'
  const result = await reviewSession({ stdout: '', stderr: `failed ${rocket}` }).tool({})
  assert.equal(result.status, 'error')
  assert.equal(result.detail.includes(rocket), true)
})

test('rejects a truncated report even if the retained tail parses', async () => {
  const session = reviewSession({ stdout: '{"status":"success","comments":[]}', lossy: true })
  assert.match((await session.tool({})).detail, /exceeded/)
})

test('cancelling a running review stops the child', async () => {
  const session = reviewSession({ hang: true })
  const result = session.tool({})
  setImmediate(() => session.controller.abort())
  await assert.rejects(result, { name: 'AbortError' })
  assert.equal(session.calls.terminated, true)
})

test('both entries let OCR default --from to HEAD and preserve quoted context', async () => {
  const { tool, command, calls } = reviewSession({ stdout: '{"status":"skipped","comments":[]}' })
  await tool({ from: 'main', backgroundFile: 'feature notes.md', analysis: true })
  await command('--from main --background-file "feature notes.md" --analysis')
  assert.deepEqual(calls.spawn[0].argv, calls.spawn[1].argv)
  assert.deepEqual(calls.spawn[0].argv.slice(-5), [
    '--analysis', '--from=main', '--background-file=feature notes.md', '--repo', '/project',
  ])
  await command('--background "check file paths"')
  assert.ok(calls.spawn[2].argv.includes('--background=check file paths'))
})

test('a failed analysis preserves review status, coverage and structured findings', async () => {
  const coverage = { selected: [{ path: 'a.go' }], completed: [{ path: 'a.go' }] }
  const report = {
    status: 'complete', review_status: 'complete', session_id: 'abc',
    comments: [{ path: 'a.go', start_line: 3, content: 'Off by one' }],
    warnings: [{ message: 'Check the scope' }],
    manifest: { schema_version: 'ocr.run-manifest/v1', terminal_state: 'complete', coverage },
    analysis_meta: { execution_status: 'failed' }, analysis: 'No analysis available',
  }
  const { tool, command } = reviewSession({ stdout: JSON.stringify(report), exitCode: 1 })
  const result = await tool({ analysis: true })
  assert.equal(result.status, 'failed')
  assert.equal(result.reviewStatus, 'complete')
  assert.equal(result.terminalState, 'complete')
  assert.equal(result.analysisStatus, 'failed')
  assert.equal(result.analysis, report.analysis)
  assert.equal(result.sessionId, 'abc')
  assert.deepEqual(result.findings, report.comments)
  assert.deepEqual(result.warnings, report.warnings)
  assert.deepEqual(result.coverage, coverage)
  assert.match(result.detail, /Coverage: 1\/1/)
  assert.match(result.detail, /Analysis: failed/)
  assert.deepEqual(await command('--analysis'), { kind: 'error', text: result.detail })
})

test('concurrent reviews keep their own session directories', async () => {
  const { ctx } = fakeContext({ stdout: '{"status":"complete","comments":[]}' })
  const signal = new AbortController().signal
  await Promise.all(['/first', '/second'].map(cwd => review(ctx, { cwd }, signal, {})))
  assert.deepEqual(ctx.subprocess.calls.spawn.map(s => [s.cwd, s.argv.at(-1)]),
    [['/first', '/first'], ['/second', '/second']])
})

test('review timeout terminates the child', async () => {
  const { ctx } = fakeContext({ hang: true })
  const result = await review(ctx, {}, new AbortController().signal, {}, 20)
  assert.equal(result.status, 'error')
  assert.match(result.detail, /timed out/)
  assert.equal(ctx.subprocess.calls.terminated, true)
})

test('a partial review stays partial even with a complete manifest and successful analysis', async () => {
  const stdout = JSON.stringify({
    status: 'complete', review_status: 'partial', comments: [],
    manifest: { schema_version: 'ocr.run-manifest/v1', terminal_state: 'complete' },
    analysis_meta: { execution_status: 'completed' }, analysis: 'Behavior changed',
  })
  const { tool, command } = reviewSession({ stdout })
  const result = await tool({ analysis: true })
  assert.equal(result.status, 'partial')
  assert.equal(result.terminalState, 'complete')
  assert.equal(result.analysis, 'Behavior changed')
  assert.equal((await command('--analysis')).kind, 'error')
})

test('quoted option values stay attached across the equals sign', async () => {
  for (const [key, flag, value] of [
    ['background', 'background', 'check file paths'],
    ['backgroundFile', 'background-file', 'feature notes.md'],
  ]) {
    const { tool, command, calls } = reviewSession({ stdout: '{"status":"skipped","comments":[]}' })
    await tool({ [key]: value })
    for (const quote of ['"', "'"]) {
      const result = await command('--' + flag + '=' + quote + value + quote)
      assert.equal(result.kind, 'success')
      assert.deepEqual(calls.spawn.at(-1).argv, calls.spawn[0].argv)
    }
    assert.equal((await command('--' + flag + '="unfinished')).kind, 'error')
    assert.equal(calls.spawn.length, 3)
  }
})

test('analysis completeness and execution are independent of a successful review', async () => {
  for (const execution of ['completed', 'failed']) {
    const partial = execution === 'completed'
    const stdout = JSON.stringify({
      status: 'complete', review_status: 'complete', comments: [],
      analysis_meta: { execution_status: execution, declared_completion: partial ? 'partial' : '' },
      analysis: partial ? 'One question remains.' : '',
    })
    const { tool, command } = reviewSession({ stdout, exitCode: 0 })
    const result = await tool({ analysis: true })
    assert.equal(result.status, 'complete')
    assert.equal(result.reviewStatus, 'complete')
    assert.equal(result.analysisStatus, execution)
    assert.equal(result.analysisDeclaredCompletion, partial ? 'partial' : undefined)
    assert.ok(result.detail.includes('Analysis: ' + execution))
    assert.equal(result.detail.includes('Investigation incomplete'), partial)
    assert.deepEqual(await command('--analysis'), { kind: 'success', text: result.detail })
  }
})

test('legacy warnings succeed while legacy errors fail', async () => {
  for (const [status, kind] of [['completed_with_warnings', 'success'], ['completed_with_errors', 'error']]) {
    const { command } = reviewSession({ stdout: JSON.stringify({ status, comments: [] }) })
    assert.equal((await command('')).kind, kind)
  }
})

test('coverage accounts for waived files separately', async () => {
  const coverage = { selected: ['a', 'b'], completed: ['a'], waived: ['b'] }
  const stdout = JSON.stringify({
    status: 'complete', comments: [],
    manifest: { schema_version: 'ocr.run-manifest/v1', terminal_state: 'complete', coverage },
  })
  const { command } = reviewSession({ stdout })
  assert.match((await command('')).text, /1\/2 covered, 0 failed, 1 waived/)
})
