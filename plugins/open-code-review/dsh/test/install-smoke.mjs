// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, symlinkSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { runProfile } from '@deepseek-ai/dsh/profile-boot'
import { createLaunchEnvironmentSnapshot } from '@deepseek-ai/dsh-launch-environment'

const bin = mkdtempSync(join(process.cwd(), 'bin-'))
symlinkSync(process.execPath, join(bin, 'node'))
process.env.PATH = `${bin}:/usr/bin:/bin`

const environment = createLaunchEnvironmentSnapshot([])
const { ctx } = await runProfile({ profile: 'smoke', environment, patchFiles: [], args: [] })
try {
  await using cleanup = new AsyncDisposableStack()
  const sessions = []
  for (const version of ['1.2.3', '4.5.6']) {
    const cwd = join(bin, version)
    mkdirSync(cwd)
    const { agent, dispose } = await ctx.agents.create({
      sessionId: 'session-' + crypto.randomUUID(), meta: { cwd },
    })
    cleanup.defer(dispose)
    sessions.push({ agent, version })
  }

  async function check(agent, expectedVersion) {
    const signal = AbortSignal.timeout(15000)
    const health = await ctx.tools.get('ocr_health', agent).execute({}, { agent, signal })
    const { result } = await ctx.commands.execute(agent, '/ocr-health', [], signal)
    if (expectedVersion) {
      assert.equal(health.status, 'ok', health.detail)
      assert.equal(health.version, expectedVersion)
      assert.deepEqual(result, { kind: 'success', text: health.detail })
    } else {
      assert.equal(health.status, 'unavailable', health.detail)
      assert.match(health.detail, /npm install -g/)
      assert.deepEqual(result, { kind: 'error', text: health.detail })
    }
  }

  await check(sessions[0].agent)
  // A version derived from the cwd exposes both host-directory fallback and session mixups.
  writeFileSync(join(bin, 'ocr'), `#!/bin/sh
if [ "$1" = review ] && [ "$6" = --preview ]; then
  echo '{"reviewable_count":1,"files":[{"path":"sample.go","will_review":true}]}'
  exit 0
fi
[ "$#" -eq 1 ] && [ "$1" = --version ] || exit 2
printf 'open-code-review %s\\n' "$(basename "$PWD")"
`, { mode: 0o755 })
  await Promise.all(sessions.map(({ agent, version }) => check(agent, version)))
  const { agent } = sessions[0]
  const signal = AbortSignal.timeout(15000)
  const preview = await ctx.tools.get('ocr_review', agent).execute({ preview: true }, { agent, signal })
  assert.equal(preview.status, 'preview', preview.detail)
  assert.match(preview.detail, /sample\.go/)
  const { result } = await ctx.commands.execute(agent, '/ocr-review --preview', [], signal)
  assert.deepEqual(result, { kind: 'success', text: preview.detail })
} finally {
  await ctx.fiber.dispose()
}
console.log('Both DSH entries passed the missing CLI and session-specific version checks.')
