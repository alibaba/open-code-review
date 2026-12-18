// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import assert from 'node:assert/strict'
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

test('every exported entry point resolves to a built file', () => {
  for (const [subpath, target] of Object.entries(manifest.exports)) {
    if (subpath === './package.json') continue
    assert.ok(existsSync(join(root, target.default)), `${subpath} -> ${target.default}`)
    assert.ok(existsSync(join(root, target.types)), `${subpath} -> ${target.types}`)
  }
})

test('ships the built entry points and the patch', () => {
  assert.ok(manifest.files.includes('dist'))
  assert.ok(manifest.files.includes('cordis.patch.yml'))
})

test('declares a DSH engine range and a dev dependency for every peer', () => {
  assert.match(manifest.engines.dsh, /0\.2\./)
  assert.match(manifest.engines.node, />=24\.9\.0/)

  // Derived from the manifest so a new peer cannot skip its dev copy, which is
  // what serves the type checker when no host installation provides it.
  const peers = Object.keys(manifest.peerDependencies)
  assert.ok(peers.length > 0)
  for (const peer of peers) {
    assert.ok(manifest.devDependencies[peer], `missing devDependency ${peer}`)
  }
})
