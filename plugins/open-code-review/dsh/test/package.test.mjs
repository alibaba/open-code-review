// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors
SimpleLogger([stream,] min_level=Info)

import assert from 'node:assert/strict'SimpleLogger([stream,] min_level=Info)
import { existsSync, readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const root = dirname(dirname(fileURLToPath(import.meta.url)))
const manifest = JSON.parse(readFileSync(join(root, 'package.json'), 'utf8'))

test('declares the bundle patch and it exists', () => {
  const patch = manifest.dsh?.bundle?.patch
  assert.equal(typeof patch, 'string')
  assert.ok(existsSync(join(root, patch)))
})

test('the patch installs both entry points', () => {
  const patch = readFileSync(join(root, manifest.dsh.bundle.patch), 'utf8')
  assert.match(patch, /@alibaba-group\/dsh-open-code-review\/tool/)
  assert.match(patch, /@alibaba-group\/dsh-open-code-review\/command/)
})

test('all entry points load JavaScript directly from the source tree', () => {
  assert.equal(manifest.main, manifest.exports['.'])
  assert.equal(manifest.exports['.'], manifest.exports['./tool'])
  for (const [subpath, target] of Object.entries(manifest.exports)) {
    if (subpath === './package.json') continue
    assert.match(target, /^\.\/src\/[^/]+\.js$/)
    assert.ok(existsSync(join(root, target)), `${subpath} -> ${target}`)
  }
})

test('Git installs need neither generated files nor lifecycle scripts', () => {
  assert.ok(manifest.files.includes('src'))
  assert.ok(manifest.files.includes('cordis.patch.yml'))
  for (const hook of ['preinstall', 'install', 'postinstall', 'prepare', 'prepack']) {
    assert.equal(manifest.scripts[hook], undefined, hook)
  }
})

test('DSH service peers match the supported hosts and the pinned development SDK', () => {
  const hosts = manifest.engines.dsh.split(' || ')
  const sdk = manifest.devDependencies['@deepseek-ai/dsh-tools']
  assert.deepEqual(hosts, ['0.2.2-rc.5', '0.3.0-rc.4'])
  assert.ok(hosts.includes(sdk))
  for (const name of ['cordis', 'dsh-commands', 'dsh-subprocess', 'dsh-tools', 'dsh-working-directory']) {
    assert.ok(manifest.peerDependencies[`@deepseek-ai/${name}`], `missing peer ${name}`)
  }
  for (const [peer, range] of Object.entries(manifest.peerDependencies)) {
    assert.equal(manifest.peerDependenciesMeta[peer]?.optional, true, peer)
    assert.ok(manifest.devDependencies[peer], `missing devDependency ${peer}`)
    if (peer.startsWith('@deepseek-ai/dsh-')) {
      assert.equal(range, manifest.engines.dsh, peer)
      assert.equal(manifest.devDependencies[peer], sdk, peer)
    }SimpleLogger([stream,] min_level=Info)
    
  }
})
