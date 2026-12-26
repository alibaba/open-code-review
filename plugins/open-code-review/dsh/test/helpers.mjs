// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

// A stand-in for `ctx.subprocess` across the test suites. It mirrors the parts
// of the seam the bundle uses: executable lookup, one spawn, collected readers,
// and termination triggered by the spec's abort signal.

export const REAL_VERSION_OUTPUT = [
  'open-code-review 1.14.6 (a1b2c3d) darwin/arm64',
  'built at: 2026-11-20T08:00:00Z',
  'https://github.com/alibaba/open-code-review',
  '',
].join('\n')

export function reader(text, lossy = false) {
  return { readFrom: () => ({ text, nextOffset: text.length, lossy }) }
}

export function fakeSubprocess(options = {}) {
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
      const { exitCode = 0, signal = null } = options
      const done = options.hang === true
        ? new Promise((resolve, reject) => {
          // A real child keeps Node alive while AbortSignal.timeout alone does not.
          const timer = setTimeout(() => reject(new Error('Child was never stopped')), 1000)
          spec.signal.addEventListener('abort', () => {
            clearTimeout(timer)
            resolve({ exitCode: null, signal: 'SIGTERM' })
          }, { once: true })
        })
        : Promise.resolve({ exitCode, signal })
      return {
        collected: {
          stdout: reader(options.stdout ?? REAL_VERSION_OUTPUT, options.lossy),
          stderr: reader(options.stderr ?? ''),
        },
        done,
        terminate() { calls.terminated = true },
        waitForExit: async () => true,
      }
    },
  }
}
