// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import assert from "node:assert/strict"
import { access, chmod, copyFile, link, mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises"
import { tmpdir } from "node:os"
import { delimiter, dirname, join } from "node:path"
import test from "node:test"
import { OpenCodeReviewPlugin } from "../dist/open-code-review.js"

async function loadPlugin(worktree) {
  const logs = []
  const hooks = await OpenCodeReviewPlugin({
    client: {
      app: {
        log: async (entry) => logs.push(entry),
      },
    },
    worktree,
  })
  return { hooks, logs }
}

async function withTemporaryDirectory(callback) {
  const directory = await mkdtemp(join(tmpdir(), "ocr-opencode-test-"))
  try {
    return await callback(directory)
  } finally {
    await rm(directory, {
      recursive: true,
      force: true,
      maxRetries: 20,
      retryDelay: 50,
    })
  }
}

async function withFakeOcr(source, callback) {
  return await withTemporaryDirectory(async (directory) => {
    if (process.platform === "win32") {
      const executable = join(directory, "ocr.exe")
      try {
        await link(process.execPath, executable)
      } catch {
        await copyFile(process.execPath, executable)
      }
      for (const command of ["review", "version", "llm", "delegate"]) {
        await writeFile(
          join(directory, command),
          `process.argv.splice(2, 0, ${JSON.stringify(command)})\n${source}\n`,
        )
      }
    } else {
      const executable = join(directory, "ocr")
      await writeFile(executable, `#!/usr/bin/env node\n${source}\n`)
      await chmod(executable, 0o755)
    }

    const previousPath = process.env.PATH
    process.env.PATH = `${directory}${delimiter}${previousPath ?? ""}`
    try {
      return await callback(directory)
    } finally {
      process.env.PATH = previousPath
    }
  })
}

// Mirrors a global npm install on Windows: only `ocr.cmd` is on PATH and the
// package launcher lives next to it. The .cmd stub fails on purpose so a test
// that still routes through the shim cannot pass.
async function withNpmShimOcr(source, callback, { isolatePath = false, node = false } = {}) {
  return await withTemporaryDirectory(async (directory) => {
    const launcherDirectory = join(
      directory,
      "node_modules",
      "@alibaba-group",
      "open-code-review",
      "bin",
    )
    await mkdir(launcherDirectory, { recursive: true })
    await writeFile(join(directory, "ocr.cmd"), "@echo off\r\nexit /b 1\r\n")
    await writeFile(join(launcherDirectory, "ocr.js"), `${source}\n`)
    if (node) {
      const executable = join(directory, "node.exe")
      try {
        await link(process.execPath, executable)
      } catch {
        await copyFile(process.execPath, executable)
      }
    }

    const previousPath = process.env.PATH
    const previousAppData = process.env.APPDATA
    // Keep resolution inside the fixture: a real %APPDATA%\npm may hold another
    // global install that would win before the case under test.
    process.env.APPDATA = directory
    process.env.PATH = isolatePath ? directory : `${directory}${delimiter}${previousPath ?? ""}`
    try {
      return await callback(directory)
    } finally {
      process.env.PATH = previousPath
      if (previousAppData === undefined) {
        delete process.env.APPDATA
      } else {
        process.env.APPDATA = previousAppData
      }
    }
  })
}

// A Bun-compiled OpenCode host reports process.versions.bun (and the Node
// compatibility version). The test runner is Node, so mark the runtime for the
// duration of a case to exercise the packaged-host branches.
async function withBunHost(callback) {
  const versions = process.versions
  const hadBun = Object.prototype.hasOwnProperty.call(versions, "bun")
  const previousBun = versions.bun
  versions.bun = "1.3.0"
  try {
    return await callback()
  } finally {
    if (hadBun) {
      versions.bun = previousBun
    } else {
      delete versions.bun
    }
  }
}

function toolContext(worktree, signal = new AbortController().signal) {
  return {
    worktree,
    directory: worktree,
    abort: signal,
  }
}

async function waitForFile(path, timeoutMs = 5_000) {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    try {
      await access(path)
      return
    } catch {
      await new Promise((resolve) => setTimeout(resolve, 10))
    }
  }
  throw new Error(`Timed out waiting for ${path}`)
}

function isProcessRunning(pid) {
  try {
    process.kill(pid, 0)
    return true
  } catch (error) {
    if (error.code === "ESRCH") return false
    throw error
  }
}

async function waitForProcessExit(pid, timeoutMs = 5_000) {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    if (!isProcessRunning(pid)) return
    await new Promise((resolve) => setTimeout(resolve, 25))
  }
  throw new Error(`Process ${pid} did not exit within ${timeoutMs}ms`)
}

async function withShortOverallTimeout(timeoutMs, callback) {
  const originalSetTimeout = globalThis.setTimeout
  const overallTimeouts = []
  globalThis.setTimeout = (handler, delay, ...args) => {
    if (delay >= 60 * 1000) {
      overallTimeouts.push(delay)
      return originalSetTimeout(handler, timeoutMs, ...args)
    }
    return originalSetTimeout(handler, delay, ...args)
  }
  try {
    await callback()
    return overallTimeouts
  } finally {
    globalThis.setTimeout = originalSetTimeout
  }
}

test("module exposes only one OpenCode plugin entry point", async () => {
  const module = await import("../dist/open-code-review.js")
  assert.deepEqual(Object.keys(module).sort(), ["OpenCodeReviewPlugin", "default"])
})

test("default export serves both plugin APIs", async () => {
  const module = await import("../dist/open-code-review.js")
  assert.equal(module.default.id, "open-code-review")
  assert.equal(typeof module.default.setup, "function")
  assert.equal(module.default.server, module.OpenCodeReviewPlugin)
})

test("plugin registers tools and preserves existing user commands", async () => {
  const { hooks, logs } = await loadPlugin("/tmp/project")

  assert.deepEqual(Object.keys(hooks.tool).sort(), [
    "ocr_delegate_preview",
    "ocr_delegate_rule",
    "ocr_health",
    "ocr_review",
  ])
  assert.equal(logs.length, 1)

  const config = {
    command: {
      "ocr-review": {
        template: "Keep my custom review command.",
      },
    },
  }
  await hooks.config(config)
  assert.equal(config.command["ocr-review"].template, "Keep my custom review command.")
  assert.match(config.command["ocr-health"].template, /ocr_health/)
  assert.match(config.command["ocr-delegate-review"].template, /ocr_delegate_preview/)
  assert.match(config.command["ocr-delegate"].template, /ocr_delegate_preview/)
})

test("plugin still registers tools when the telemetry log call fails", async () => {
  const hooks = await OpenCodeReviewPlugin({
    client: {
      app: {
        log: async () => {
          throw new Error("log service unavailable")
        },
      },
    },
    worktree: "/tmp/project",
  })
  assert.deepEqual(Object.keys(hooks.tool).sort(), [
    "ocr_delegate_preview",
    "ocr_delegate_rule",
    "ocr_health",
    "ocr_review",
  ])
})

test("fake OCR helper removes its temporary directory", async () => {
  let temporaryDirectory
  await withFakeOcr("", async (directory) => {
    temporaryDirectory = directory
  })
  await assert.rejects(access(temporaryDirectory), { code: "ENOENT" })
})

test("ocr_review trims and passes multi-paragraph background through a private temporary file", async () => {
  const background = ` \nReview requirements\n\n${"x".repeat(6_000)}\n\t `
  await withFakeOcr(
    [
      "const fs = require('node:fs')",
      "const path = require('node:path')",
      "const args = process.argv.slice(2)",
      "const backgroundIndex = args.indexOf('--background-file')",
      "const backgroundPath = args[backgroundIndex + 1]",
      "console.log(JSON.stringify({",
      "  status: 'success',",
      "  argv: args,",
      "  backgroundPath,",
      "  background: fs.readFileSync(backgroundPath, 'utf8'),",
      "  backgroundMode: fs.statSync(backgroundPath).mode & 0o777,",
      "  backgroundDirectoryMode: fs.statSync(path.dirname(backgroundPath)).mode & 0o777,",
      "}))",
    ].join("\n"),
    async (worktree) => {
      const { hooks } = await loadPlugin(worktree)
      const output = await hooks.tool.ocr_review.execute(
        { background, timeoutMinutes: 30 },
        toolContext(worktree),
      )
      const parsed = JSON.parse(output)
      assert.equal(parsed.background, background.trim())
      assert.equal(parsed.argv.includes("--background"), false)
      assert.deepEqual(parsed.argv, [
        "review",
        "--audience",
        "agent",
        "--format",
        "json",
        "--repo",
        worktree,
        "--background-file",
        parsed.backgroundPath,
        "--timeout",
        "30",
      ])
      if (process.platform !== "win32") {
        assert.equal(parsed.backgroundMode, 0o600)
        assert.equal(parsed.backgroundDirectoryMode, 0o700)
      }
      await assert.rejects(access(parsed.backgroundPath), { code: "ENOENT" })
      await assert.rejects(access(dirname(parsed.backgroundPath)), { code: "ENOENT" })
    },
  )
})

test("ocr_review treats whitespace-only background as absent", async () => {
  await withFakeOcr(
    "console.log(JSON.stringify({status:'success', argv:process.argv.slice(2)}))",
    async (worktree) => {
      const { hooks } = await loadPlugin(worktree)
      const output = await hooks.tool.ocr_review.execute(
        { background: "  \n\t " },
        toolContext(worktree),
      )
      assert.deepEqual(JSON.parse(output).argv, [
        "review",
        "--audience",
        "agent",
        "--format",
        "json",
        "--repo",
        worktree,
      ])
    },
  )
})

test("ocr_review passes suspicious-looking refs as one argv value without a shell", async () => {
  await withFakeOcr(
    "console.log(JSON.stringify({status:'success', argv:process.argv.slice(2)}))",
    async (worktree) => {
      const { hooks } = await loadPlugin(worktree)
      const output = await hooks.tool.ocr_review.execute(
        {
          commit: "main; touch /tmp/unsafe",
          exclude: "**/*.generated.ts,dist/**",
        },
        toolContext(worktree),
      )
      assert.deepEqual(JSON.parse(output).argv, [
        "review",
        "--audience",
        "agent",
        "--format",
        "json",
        "--repo",
        worktree,
        "--commit",
        "main; touch /tmp/unsafe",
        "--exclude",
        "**/*.generated.ts,dist/**",
      ])
    },
  )
})

function reviewArgv(worktree) {
  return [
    "review",
    "--audience",
    "agent",
    "--format",
    "json",
    "--repo",
    worktree,
    "--commit",
    "HEAD^",
    "--exclude",
    "100%PATH%",
  ]
}

test(
  "ocr_review starts the npm launcher on Windows so refs reach OCR unchanged",
  { skip: process.platform !== "win32" },
  async () => {
    await withBunHost(() =>
      withNpmShimOcr(
        "console.log(JSON.stringify({status:'success', argv:process.argv.slice(2), bun:process.env.BUN_BE_BUN ?? null}))",
        async (worktree) => {
          const { hooks } = await loadPlugin(worktree)
          const output = await hooks.tool.ocr_review.execute(
            {
              commit: "HEAD^",
              exclude: "100%PATH%",
            },
            toolContext(worktree),
          )
          const parsed = JSON.parse(output)
          assert.deepEqual(parsed.argv, reviewArgv(worktree))
          // A real node.exe on PATH is the interpreter, not the packaged host.
          assert.equal(parsed.bun, null)
        },
        { isolatePath: true, node: true },
      ),
    )
  },
)

test(
  "ocr_review uses the Bun host's CLI mode when no node is on PATH",
  { skip: process.platform !== "win32" },
  async () => {
    assert.equal(process.env.BUN_BE_BUN, undefined)
    await withBunHost(() =>
      withNpmShimOcr(
        "console.log(JSON.stringify({status:'success', argv:process.argv.slice(2), bun:process.env.BUN_BE_BUN ?? null}))",
        async (worktree) => {
          const { hooks } = await loadPlugin(worktree)
          const output = await hooks.tool.ocr_review.execute(
            {
              commit: "HEAD^",
              exclude: "100%PATH%",
            },
            toolContext(worktree),
          )
          const parsed = JSON.parse(output)
          assert.deepEqual(parsed.argv, reviewArgv(worktree))
          // A packaged host is not a JS interpreter: the launcher only runs
          // because the child is started in Bun's documented CLI mode.
          assert.equal(parsed.bun, "1")
        },
        { isolatePath: true },
      ),
    )
  },
)

test("ocr_review rejects incompatible review targets before starting OCR", async () => {
  await withTemporaryDirectory(async (worktree) => {
    const { hooks } = await loadPlugin(worktree)

    await assert.rejects(
      hooks.tool.ocr_review.execute(
        { commit: "abc", from: "main", to: "feature" },
        toolContext(worktree),
      ),
      /either 'commit' or a 'from'\/'to' range/,
    )
    await assert.rejects(
      hooks.tool.ocr_review.execute(
        { from: "main" },
        toolContext(worktree),
      ),
      /Both 'from' and 'to'/,
    )
    await assert.rejects(
      hooks.tool.ocr_review.execute(
        { preview: true, resume: "session-1" },
        toolContext(worktree),
      ),
      /cannot be used together/,
    )
    await assert.rejects(
      hooks.tool.ocr_review.execute(
        { resume: "session-1", commit: "abc" },
        toolContext(worktree),
      ),
      /'resume' cannot be combined/,
    )
    await assert.rejects(
      hooks.tool.ocr_review.execute(
        { resume: "session-1", from: "main", to: "feature" },
        toolContext(worktree),
      ),
      /'resume' cannot be combined/,
    )
  })
})

test("preview omits JSON mode and adds --preview", async () => {
  await withFakeOcr(
    "console.log(process.argv.slice(2).join('\\n'))",
    async (worktree) => {
      const { hooks } = await loadPlugin(worktree)
      const output = await hooks.tool.ocr_review.execute(
        { preview: true },
        toolContext(worktree),
      )
      assert.deepEqual(output.split("\n"), [
        "review",
        "--audience",
        "agent",
        "--repo",
        worktree,
        "--preview",
      ])
    },
  )
})

test("ocr_review reports non-zero exits with OCR output", async () => {
  await withFakeOcr(
    "console.error('missing credentials'); process.exit(7)",
    async (worktree) => {
      const { hooks } = await loadPlugin(worktree)
      await assert.rejects(
        hooks.tool.ocr_review.execute({}, toolContext(worktree)),
        (error) => {
          assert.equal(error.name, "OcrExecutionError")
          assert.equal(error.exitCode, 7)
          assert.match(error.message, /missing credentials/)
          return true
        },
      )
    },
  )
})

test("ocr_review preserves output from the Windows command shim", { skip: process.platform !== "win32" }, async () => {
  await withFakeOcr(
    "console.error('windows shim output'); process.exit(7)",
    async (worktree) => {
      const { hooks } = await loadPlugin(worktree)
      await assert.rejects(
        hooks.tool.ocr_review.execute({}, toolContext(worktree)),
        (error) => {
          assert.equal(error.name, "OcrExecutionError")
          assert.equal(error.exitCode, 7)
          assert.match(error.message, /windows shim output/)
          return true
        },
      )
    },
  )
})

test("ocr_review removes its temporary background after a non-zero exit", async () => {
  await withFakeOcr(
    [
      "const fs = require('node:fs')",
      "const args = process.argv.slice(2)",
      "const backgroundIndex = args.indexOf('--background-file')",
      "fs.writeFileSync('background-path.txt', args[backgroundIndex + 1])",
      "console.error('review failed')",
      "process.exit(7)",
    ].join("\n"),
    async (worktree) => {
      const { hooks } = await loadPlugin(worktree)
      await assert.rejects(
        hooks.tool.ocr_review.execute(
          { background: "Failure cleanup context" },
          toolContext(worktree),
        ),
        /review failed/,
      )
      const backgroundPath = await readFile(join(worktree, "background-path.txt"), "utf8")
      await assert.rejects(access(backgroundPath), { code: "ENOENT" })
      await assert.rejects(access(dirname(backgroundPath)), { code: "ENOENT" })
    },
  )
})

test("ocr_review reports child process signal termination", { skip: process.platform === "win32" }, async () => {
  await withFakeOcr(
    "process.kill(process.pid, 'SIGTERM')",
    async (worktree) => {
      const { hooks } = await loadPlugin(worktree)
      await assert.rejects(
        hooks.tool.ocr_review.execute({}, toolContext(worktree)),
        (error) => {
          assert.equal(error.name, "OcrExecutionError")
          assert.equal(error.exitCode, null)
          assert.equal(error.signal, "SIGTERM")
          assert.match(error.message, /terminated by signal SIGTERM/)
          return true
        },
      )
    },
  )
})

test("ocr_review explains how to install a missing OCR executable", async () => {
  await withTemporaryDirectory(async (directory) => {
    const previousPath = process.env.PATH
    process.env.PATH = directory
    try {
      const { hooks } = await loadPlugin(directory)
      await assert.rejects(
        hooks.tool.ocr_review.execute({}, toolContext(directory)),
        /npm install -g @alibaba-group\/open-code-review/,
      )
    } finally {
      process.env.PATH = previousPath
    }
  })
})

test("ocr_review terminates when OpenCode cancels the tool", async () => {
  await withFakeOcr(
    [
      "const fs = require('node:fs')",
      "const args = process.argv.slice(2)",
      "const backgroundIndex = args.indexOf('--background-file')",
      "fs.writeFileSync('background-path.txt', args[backgroundIndex + 1])",
      "fs.writeFileSync('ocr-child.pid', String(process.pid))",
      "setInterval(() => {}, 1000)",
    ].join("\n"),
    async (worktree) => {
      const { hooks } = await loadPlugin(worktree)
      const controller = new AbortController()
      const execution = hooks.tool.ocr_review.execute(
        { background: "Cancellation cleanup context" },
        toolContext(worktree, controller.signal),
      )
      const pathRecord = join(worktree, "background-path.txt")
      await waitForFile(pathRecord)
      const backgroundPath = await readFile(pathRecord, "utf8")
      const pidRecord = join(worktree, "ocr-child.pid")
      await waitForFile(pidRecord)
      const pid = Number(await readFile(pidRecord, "utf8"))
      controller.abort()
      await assert.rejects(
        execution,
        /cancelled by OpenCode/,
      )
      await assert.rejects(access(backgroundPath), { code: "ENOENT" })
      await assert.rejects(access(dirname(backgroundPath)), { code: "ENOENT" })
      try {
        await waitForProcessExit(pid)
      } finally {
        if (isProcessRunning(pid)) {
          process.kill(pid, "SIGKILL")
        }
      }
    },
  )
})

test("ocr_review force-kills a child that ignores cancellation", async () => {
  await withFakeOcr(
    [
      "require('node:fs').writeFileSync('ocr-child.pid', String(process.pid))",
      "process.on('SIGTERM', () => {})",
      "setInterval(() => {}, 1000)",
    ].join("\n"),
    async (worktree) => {
      const { hooks } = await loadPlugin(worktree)
      const controller = new AbortController()
      const execution = hooks.tool.ocr_review.execute(
        {},
        toolContext(worktree, controller.signal),
      )
      const pidPath = join(worktree, "ocr-child.pid")
      await waitForFile(pidPath)
      const pid = Number(await readFile(pidPath, "utf8"))

      controller.abort()
      await assert.rejects(execution, /cancelled by OpenCode/)
      try {
        await waitForProcessExit(pid)
      } finally {
        if (isProcessRunning(pid)) {
          process.kill(pid, "SIGKILL")
        }
      }
    },
  )
})

test("ocr_review kills the whole process group on cancellation", { skip: process.platform === "win32" }, async () => {
  const grandchildSource = [
    "require('node:fs').writeFileSync('grandchild.pid', String(process.pid))",
    "setInterval(() => {}, 1000)",
  ].join("\n")
  await withFakeOcr(
    [
      "const { spawn } = require('node:child_process')",
      `const g = spawn(process.execPath, ['-e', ${JSON.stringify(grandchildSource)}], { stdio: 'ignore' })`,
      "g.unref()",
      "setInterval(() => {}, 1000)",
    ].join("\n"),
    async (worktree) => {
      const { hooks } = await loadPlugin(worktree)
      const controller = new AbortController()
      const execution = hooks.tool.ocr_review.execute(
        {},
        toolContext(worktree, controller.signal),
      )
      const pidPath = join(worktree, "grandchild.pid")
      await waitForFile(pidPath)
      const pid = Number(await readFile(pidPath, "utf8"))

      controller.abort()
      await assert.rejects(execution, /cancelled by OpenCode/)
      try {
        await waitForProcessExit(pid)
      } finally {
        if (isProcessRunning(pid)) {
          process.kill(pid, "SIGKILL")
        }
      }
    },
  )
})

test("ocr_review defaults to 30-minute overall timeout", async () => {
  await withFakeOcr(
    "console.log('{\"status\":\"success\",\"findings\":[]}')",
    async (worktree) => {
      const { hooks } = await loadPlugin(worktree)
      const originalSetTimeout = globalThis.setTimeout
      const overallTimeouts = []
      globalThis.setTimeout = (handler, delay, ...args) => {
        if (delay >= 60 * 1000) {
          overallTimeouts.push(delay)
        }
        return originalSetTimeout(handler, delay, ...args)
      }
      try {
        await hooks.tool.ocr_review.execute({}, toolContext(worktree))
      } finally {
        globalThis.setTimeout = originalSetTimeout
      }
      assert.deepEqual(overallTimeouts, [30 * 60 * 1000])
    },
  )
})

test("ocr_review keeps per-file and overall timeouts independent", async () => {
  await withFakeOcr(
    "setInterval(() => {}, 1000)",
    async (worktree) => {
      const { hooks } = await loadPlugin(worktree)
      const overallTimeouts = await withShortOverallTimeout(20, async () => {
        await assert.rejects(
          hooks.tool.ocr_review.execute(
            { timeoutMinutes: 30, overallTimeoutMinutes: 45 },
            toolContext(worktree),
          ),
          /timed out after 2700 seconds/,
        )
      })
      assert.deepEqual(overallTimeouts, [45 * 60 * 1000])
    },
  )
})

test("ocr_review enforces one output limit across stdout and stderr", async () => {
  await withFakeOcr(
    [
      "process.stdout.write('a'.repeat(6 * 1024 * 1024))",
      "process.stderr.write('b'.repeat(6 * 1024 * 1024))",
    ].join("\n"),
    async (worktree) => {
      const { hooks } = await loadPlugin(worktree)
      await assert.rejects(
        hooks.tool.ocr_review.execute({}, toolContext(worktree)),
        /output exceeded the 10485760-byte safety limit/,
      )
    },
  )
})

test("ocr_review rejects invalid JSON output", async () => {
  await withFakeOcr(
    "console.log('not json')",
    async (worktree) => {
      const { hooks } = await loadPlugin(worktree)
      await assert.rejects(
        hooks.tool.ocr_review.execute({}, toolContext(worktree)),
        /invalid JSON/,
      )
    },
  )
})

test("ocr_review reports no output instead of invalid JSON when OCR prints nothing", async () => {
  await withFakeOcr("", async (worktree) => {
    const { hooks } = await loadPlugin(worktree)
    const output = await hooks.tool.ocr_review.execute({}, toolContext(worktree))
    assert.match(output, /No changes detected/)
  })
})

test("ocr_review preserves valid JSON after validation", async () => {
  await withFakeOcr(
    "console.log('{\"status\":\"success\",\"findings\":[]}')",
    async (worktree) => {
      const { hooks } = await loadPlugin(worktree)
      const output = await hooks.tool.ocr_review.execute(
        {},
        toolContext(worktree),
      )
      assert.equal(output, "{\"status\":\"success\",\"findings\":[]}")
    },
  )
})

test("ocr_health reports both version success and LLM failure", async () => {
  await withFakeOcr(
    [
      "if (process.argv[2] === 'version') {",
      "  console.log('OpenCodeReview 1.2.3')",
      "} else {",
      "  console.error('missing LLM credentials')",
      "  process.exitCode = 7",
      "}",
    ].join("\n"),
    async (worktree) => {
      const { hooks } = await loadPlugin(worktree)
      const output = await hooks.tool.ocr_health.execute(
        {},
        toolContext(worktree),
      )
      assert.match(output, /OpenCodeReview 1\.2\.3/)
      assert.match(output, /LLM connection check failed: missing LLM credentials/)
    },
  )
})

test("ocr_health works when no abort signal is provided", async () => {
  await withFakeOcr(
    [
      "if (process.argv[2] === 'version') {",
      "  console.log('OpenCodeReview 1.2.3')",
      "} else {",
      "  console.error('missing LLM credentials')",
      "  process.exitCode = 7",
      "}",
    ].join("\n"),
    async (worktree) => {
      const { hooks } = await loadPlugin(worktree)
      const output = await hooks.tool.ocr_health.execute(
        {},
        { worktree, directory: worktree },
      )
      assert.match(output, /OpenCodeReview 1\.2\.3/)
      assert.match(output, /LLM connection check failed: missing LLM credentials/)
    },
  )
})

test("ocr_health preserves OpenCode cancellation", async () => {
  await withFakeOcr(
    "setInterval(() => {}, 1000)",
    async (worktree) => {
      const { hooks } = await loadPlugin(worktree)
      const controller = new AbortController()
      const execution = hooks.tool.ocr_health.execute(
        {},
        toolContext(worktree, controller.signal),
      )
      setTimeout(() => controller.abort(), 20)
      await assert.rejects(execution, /cancelled by OpenCode/)
    },
  )
})

function stubV2Context({ directory, commands = [], failSessionLookup = false } = {}) {
  const tools = []
  const addedCommands = []
  const prompts = []
  return {
    ctx: {
      tool: {
        transform: async (callback) => callback({
          add: (definition) => tools.push(definition),
          list: () => [],
          get: () => undefined,
          update: () => {},
          remove: () => {},
          namespace: () => {},
        }),
        reload: async () => {},
      },
      command: {
        list: async () => ({ data: commands.map((name) => ({ name })) }),
        transform: async (callback) => callback({
          add: (definition) => addedCommands.push(definition),
        }),
        reload: async () => {},
      },
      session: {
        get: async () => {
          if (failSessionLookup) throw new Error("session gone")
          return { location: { directory } }
        },
        prompt: async (input) => {
          prompts.push(input)
          return {}
        },
      },
      location: { directory },
    },
    tools,
    addedCommands,
    prompts,
  }
}

function v2ToolContext() {
  return {
    sessionID: "session-test",
    agent: "build",
    messageID: "message-test",
    id: "call-test",
    progress: async () => {},
  }
}

test("v2 setup registers both tools and both commands", async () => {
  const module = await import("../dist/open-code-review.js")
  const { ctx, tools, addedCommands } = stubV2Context({ directory: "/tmp/project" })
  await module.default.setup(ctx)
  assert.deepEqual(tools.map((definition) => definition.name).sort(), [
    "ocr_delegate_preview",
    "ocr_delegate_rule",
    "ocr_health",
    "ocr_review",
  ])
  assert.deepEqual(addedCommands.map((definition) => definition.name).sort(), [
    "ocr-delegate",
    "ocr-delegate-review",
    "ocr-health",
    "ocr-review",
  ])
})

test("v2 numeric inputs require positive integers", async () => {
  const module = await import("../dist/open-code-review.js")
  const { ctx, tools } = stubV2Context({ directory: "/tmp/project" })
  await module.default.setup(ctx)
  const review = tools.find((definition) => definition.name === "ocr_review")
  for (const field of ["concurrency", "timeoutMinutes", "overallTimeoutMinutes", "maxTools", "maxGitProcesses"]) {
    assert.deepEqual(
      { type: review.input.properties[field].type, minimum: review.input.properties[field].minimum },
      { type: "integer", minimum: 1 },
    )
  }
  const preview = tools.find((definition) => definition.name === "ocr_delegate_preview")
  for (const field of ["maxGitProcesses", "timeoutSeconds"]) {
    assert.deepEqual(
      { type: preview.input.properties[field].type, minimum: preview.input.properties[field].minimum },
      { type: "integer", minimum: 1 },
    )
  }
  const rule = tools.find((definition) => definition.name === "ocr_delegate_rule")
  for (const field of ["maxGitProcesses", "timeoutSeconds"]) {
    assert.deepEqual(
      { type: rule.input.properties[field].type, minimum: rule.input.properties[field].minimum },
      { type: "integer", minimum: 1 },
    )
  }
})

test("v2 preserves user-defined commands", async () => {
  const module = await import("../dist/open-code-review.js")
  const { ctx, addedCommands } = stubV2Context({ directory: "/tmp/project", commands: ["ocr-review"] })
  await module.default.setup(ctx)
  assert.deepEqual(addedCommands.map((definition) => definition.name).sort(), [
    "ocr-delegate",
    "ocr-delegate-review",
    "ocr-health",
  ])
})

test("v2 ocr_review preview resolves cwd from the session location", async () => {
  await withFakeOcr(
    "console.log(process.argv.slice(2).join('\\n'))",
    async (worktree) => {
      const module = await import("../dist/open-code-review.js")
      const { ctx, tools } = stubV2Context({ directory: worktree })
      await module.default.setup(ctx)
      const review = tools.find((definition) => definition.name === "ocr_review")
      const output = await review.execute({ preview: true }, v2ToolContext())
      assert.deepEqual(output.content.split("\n"), [
        "review",
        "--audience",
        "agent",
        "--repo",
        worktree,
        "--preview",
      ])
    },
  )
})

test("v2 falls back to the plugin location when session lookup fails", async () => {
  await withFakeOcr(
    "console.log(process.argv.slice(2).join('\\n'))",
    async (worktree) => {
      const module = await import("../dist/open-code-review.js")
      const { ctx, tools } = stubV2Context({ directory: worktree, failSessionLookup: true })
      await module.default.setup(ctx)
      const review = tools.find((definition) => definition.name === "ocr_review")
      const output = await review.execute({ preview: true }, v2ToolContext())
      // A Windows worktree path contains backslashes, which are regex escapes.
      const escapedWorktree = worktree.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")
      assert.match(output.content, new RegExp(`--repo\n${escapedWorktree}\n--preview`))
    },
  )
})

test("v2 ocr-review command renders review intent with sentence break", async () => {
  const module = await import("../dist/open-code-review.js")
  const { ctx, addedCommands, prompts } = stubV2Context({ directory: "/tmp/project" })
  await module.default.setup(ctx)
  const command = addedCommands.find((definition) => definition.name === "ocr-review")
  await command.execute({ sessionID: "session-test", prompt: { text: "my staged changes" }, delivery: "steer" })
  assert.match(prompts[0].text, /business context:my staged changes\. If no target is specified/)
  await command.execute({ sessionID: "session-test", prompt: {}, delivery: "steer" })
  assert.match(prompts[1].text, /business context:\. If no target is specified/)
  assert.doesNotMatch(prompts[1].text, /  /)
})

test("ocr_review forwards backgroundFile as --background-file", async () => {
  await withFakeOcr(
    "console.log(JSON.stringify({status:'success', argv:process.argv.slice(2)}))",
    async (worktree) => {
      const { hooks } = await loadPlugin(worktree)
      const output = await hooks.tool.ocr_review.execute(
        { backgroundFile: "docs/context.md" },
        toolContext(worktree),
      )
      assert.deepEqual(JSON.parse(output).argv, [
        "review",
        "--audience",
        "agent",
        "--format",
        "json",
        "--repo",
        worktree,
        "--background-file",
        "docs/context.md",
      ])
    },
  )
})

test("ocr_review rejects background combined with backgroundFile", async () => {
  await withTemporaryDirectory(async (worktree) => {
    const { hooks } = await loadPlugin(worktree)
    await assert.rejects(
      hooks.tool.ocr_review.execute(
        { background: "inline context", backgroundFile: "docs/context.md" },
        toolContext(worktree),
      ),
      /either 'background' or 'backgroundFile'/,
    )
  })
})

test("ocr_review reports the terminating signal rather than a fabricated exit code", { skip: process.platform === "win32" }, async () => {
  await withFakeOcr(
    "process.kill(process.pid, 'SIGKILL')",
    async (worktree) => {
      const { hooks } = await loadPlugin(worktree)
      await assert.rejects(
        hooks.tool.ocr_review.execute({}, toolContext(worktree)),
        (error) => {
          assert.equal(error.name, "OcrExecutionError")
          assert.equal(error.exitCode, null)
          assert.equal(error.signal, "SIGKILL")
          assert.match(error.message, /terminated by signal SIGKILL/)
          return true
        },
      )
    },
  )
})

test("v2 exposes backgroundFile in the tool input schema", async () => {
  const module = await import("../dist/open-code-review.js")
  const { ctx, tools } = stubV2Context({ directory: "/tmp/project" })
  await module.default.setup(ctx)
  const review = tools.find((definition) => definition.name === "ocr_review")
  // additionalProperties is false, so an undeclared input is unreachable on 2.x
  // even though buildReviewArgs would forward it.
  assert.equal(review.input.additionalProperties, false)
  assert.equal(review.input.properties.backgroundFile?.type, "string")
})

test("ocr_delegate_preview executes ocr delegate preview with json format and returns parsed output", async () => {
  await withFakeOcr(
    [
      "console.log(JSON.stringify({",
      "  schema_version: '1',",
      "  mode: 'workspace',",
      "  reviewable_files: [{ path: 'main.go', status: 'modified' }],",
      "  excluded_files: [],",
      "  argv: process.argv.slice(2)",
      "}))",
    ].join("\n"),
    async (worktree) => {
      const { hooks } = await loadPlugin(worktree)
      const output = await hooks.tool.ocr_delegate_preview.execute(
        {
          exclude: "*.md",
          rule: ".rules.json",
          maxGitProcesses: 4,
          timeoutSeconds: 30,
        },
        toolContext(worktree),
      )
      const parsed = JSON.parse(output)
      assert.equal(parsed.schema_version, "1")
      assert.equal(parsed.mode, "workspace")
      assert.equal(parsed.reviewable_files[0].path, "main.go")
      assert.deepEqual(parsed.argv, [
        "delegate",
        "preview",
        "--format",
        "json",
        "--repo",
        worktree,
        "--exclude",
        "*.md",
        "--rule",
        ".rules.json",
        "--max-git-procs",
        "4",
      ])
    },
  )
})

test("ocr_delegate_preview forwards commit and range options", async () => {
  await withFakeOcr(
    "console.log(JSON.stringify({ status: 'ok', argv: process.argv.slice(2) }))",
    async (worktree) => {
      const { hooks } = await loadPlugin(worktree)
      const commitOutput = await hooks.tool.ocr_delegate_preview.execute(
        { commit: "abc1234" },
        toolContext(worktree),
      )
      assert.deepEqual(JSON.parse(commitOutput).argv, [
        "delegate",
        "preview",
        "--format",
        "json",
        "--repo",
        worktree,
        "--commit",
        "abc1234",
      ])

      const rangeOutput = await hooks.tool.ocr_delegate_preview.execute(
        { from: "main", to: "feature" },
        toolContext(worktree),
      )
      assert.deepEqual(JSON.parse(rangeOutput).argv, [
        "delegate",
        "preview",
        "--format",
        "json",
        "--repo",
        worktree,
        "--from",
        "main",
        "--to",
        "feature",
      ])
    },
  )
})

test("ocr_delegate_preview rejects invalid target combinations", async () => {
  await withTemporaryDirectory(async (worktree) => {
    const { hooks } = await loadPlugin(worktree)
    await assert.rejects(
      hooks.tool.ocr_delegate_preview.execute({ from: "main" }, toolContext(worktree)),
      /Both 'from' and 'to' are required/,
    )
    await assert.rejects(
      hooks.tool.ocr_delegate_preview.execute({ to: "feature" }, toolContext(worktree)),
      /Both 'from' and 'to' are required/,
    )
    await assert.rejects(
      hooks.tool.ocr_delegate_preview.execute({ commit: "abc", from: "main", to: "feature" }, toolContext(worktree)),
      /Use either 'commit' or a 'from'\/'to' range/,
    )
    await assert.rejects(
      hooks.tool.ocr_delegate_preview.execute(
        { background: "context", backgroundFile: "doc.md" },
        toolContext(worktree),
      ),
      /Use either 'background' or 'backgroundFile'/,
    )
  })
})

test("ocr_delegate_preview trims and passes background through a private temporary file", async () => {
  await withFakeOcr(
    [
      "import('node:fs/promises').then(async (fs) => {",
      "  const fileIndex = process.argv.indexOf('--background-file')",
      "  const content = await fs.readFile(process.argv[fileIndex + 1], 'utf8')",
      "  console.log(JSON.stringify({ content, argv: process.argv.slice(2) }))",
      "})",
    ].join("\n"),
    async (worktree) => {
      const { hooks } = await loadPlugin(worktree)
      const output = await hooks.tool.ocr_delegate_preview.execute(
        { background: "  Review requirement context  " },
        toolContext(worktree),
      )
      const parsed = JSON.parse(output)
      assert.equal(parsed.content, "Review requirement context")
      assert.ok(parsed.argv.includes("--background-file"))
      assert.ok(!parsed.argv.includes("--background"))
    },
  )
})

test("ocr_delegate_preview forwards backgroundFile as --background-file", async () => {
  await withFakeOcr(
    "console.log(JSON.stringify({ argv: process.argv.slice(2) }))",
    async (worktree) => {
      const { hooks } = await loadPlugin(worktree)
      const output = await hooks.tool.ocr_delegate_preview.execute(
        { backgroundFile: "requirements.md" },
        toolContext(worktree),
      )
      assert.deepEqual(JSON.parse(output).argv, [
        "delegate",
        "preview",
        "--format",
        "json",
        "--repo",
        worktree,
        "--background-file",
        "requirements.md",
      ])
    },
  )
})

test("ocr_delegate_rule executes ocr delegate rule with json format and path arguments", async () => {
  await withFakeOcr(
    [
      "console.log(JSON.stringify({",
      "  schema_version: '1',",
      "  groups: [{ group_id: 1, files: ['src/a.ts', 'src/b.ts'], rule: 'Check error handling' }],",
      "  argv: process.argv.slice(2)",
      "}))",
    ].join("\n"),
    async (worktree) => {
      const { hooks } = await loadPlugin(worktree)
      const output = await hooks.tool.ocr_delegate_rule.execute(
        {
          paths: ["src/a.ts", "src/b.ts"],
          from: "main",
          to: "feature",
          rule: "custom-rule.json",
          maxGitProcesses: 2,
        },
        toolContext(worktree),
      )
      const parsed = JSON.parse(output)
      assert.equal(parsed.schema_version, "1")
      assert.equal(parsed.groups[0].group_id, 1)
      assert.deepEqual(parsed.argv, [
        "delegate",
        "rule",
        "--format",
        "json",
        "--repo",
        worktree,
        "--from",
        "main",
        "--to",
        "feature",
        "--rule",
        "custom-rule.json",
        "--max-git-procs",
        "2",
        "--",
        "src/a.ts",
        "src/b.ts",
      ])
    },
  )
})

test("ocr_delegate_rule supports comma or space separated string for paths", async () => {
  await withFakeOcr(
    "console.log(JSON.stringify({ argv: process.argv.slice(2) }))",
    async (worktree) => {
      const { hooks } = await loadPlugin(worktree)
      const output = await hooks.tool.ocr_delegate_rule.execute(
        { paths: "file1.ts, file2.ts   file3.ts" },
        toolContext(worktree),
      )
      const parsed = JSON.parse(output)
      const sepIndex = parsed.argv.indexOf("--")
      assert.deepEqual(parsed.argv.slice(sepIndex + 1), ["file1.ts", "file2.ts", "file3.ts"])
    },
  )
})

test("ocr_delegate_rule rejects empty paths and invalid target combinations", async () => {
  await withTemporaryDirectory(async (worktree) => {
    const { hooks } = await loadPlugin(worktree)
    await assert.rejects(
      hooks.tool.ocr_delegate_rule.execute({ paths: [] }, toolContext(worktree)),
      /At least one file path is required/,
    )
    await assert.rejects(
      hooks.tool.ocr_delegate_rule.execute({ paths: "" }, toolContext(worktree)),
      /At least one file path is required/,
    )
    await assert.rejects(
      hooks.tool.ocr_delegate_rule.execute({ paths: ["a.ts"], from: "main" }, toolContext(worktree)),
      /Both 'from' and 'to' are required/,
    )
    await assert.rejects(
      hooks.tool.ocr_delegate_rule.execute({ paths: ["a.ts"], commit: "abc", from: "main", to: "feat" }, toolContext(worktree)),
      /Use either 'commit' or a 'from'\/'to' range/,
    )
  })
})

test("delegate tools reject invalid JSON output", async () => {
  await withFakeOcr(
    "console.log('not valid json')",
    async (worktree) => {
      const { hooks } = await loadPlugin(worktree)
      await assert.rejects(
        hooks.tool.ocr_delegate_preview.execute({}, toolContext(worktree)),
        /OpenCodeReview returned invalid JSON/,
      )
      await assert.rejects(
        hooks.tool.ocr_delegate_rule.execute({ paths: ["a.ts"] }, toolContext(worktree)),
        /OpenCodeReview returned invalid JSON/,
      )
    },
  )
})

test("v2 exposes delegate tools with complete schemas and disallows additional properties", async () => {
  const module = await import("../dist/open-code-review.js")
  const { ctx, tools } = stubV2Context({ directory: "/tmp/project" })
  await module.default.setup(ctx)

  const preview = tools.find((definition) => definition.name === "ocr_delegate_preview")
  assert.equal(preview.input.additionalProperties, false)
  assert.match(
    preview.input.properties.backgroundFile?.description ?? "",
    /A relative path resolves against the repository root/,
  )
  assert.deepEqual(
    Object.keys(preview.input.properties).sort(),
    ["background", "backgroundFile", "commit", "exclude", "from", "maxGitProcesses", "rule", "timeoutSeconds", "to"].sort(),
  )

  const rule = tools.find((definition) => definition.name === "ocr_delegate_rule")
  assert.equal(rule.input.additionalProperties, false)
  assert.deepEqual(rule.input.required, ["paths"])
  assert.deepEqual(rule.input.properties.paths.oneOf, [
    { type: "array", items: { type: "string" } },
    { type: "string" },
  ])
  assert.deepEqual(
    Object.keys(rule.input.properties).sort(),
    ["commit", "from", "maxGitProcesses", "paths", "rule", "timeoutSeconds", "to"].sort(),
  )
})

test("v2 executes ocr_delegate_preview and ocr_delegate_rule resolving cwd from session", async () => {
  await withFakeOcr(
    "console.log(JSON.stringify({ argv: process.argv.slice(2) }))",
    async (worktree) => {
      const module = await import("../dist/open-code-review.js")
      const { ctx, tools } = stubV2Context({ directory: worktree })
      await module.default.setup(ctx)

      const previewTool = tools.find((definition) => definition.name === "ocr_delegate_preview")
      const previewRes = await previewTool.execute({ commit: "head1" }, v2ToolContext())
      assert.deepEqual(JSON.parse(previewRes.content).argv, [
        "delegate",
        "preview",
        "--format",
        "json",
        "--repo",
        worktree,
        "--commit",
        "head1",
      ])

      const ruleTool = tools.find((definition) => definition.name === "ocr_delegate_rule")
      const ruleRes = await ruleTool.execute({ paths: ["file.go"] }, v2ToolContext())
      assert.deepEqual(JSON.parse(ruleRes.content).argv, [
        "delegate",
        "rule",
        "--format",
        "json",
        "--repo",
        worktree,
        "--",
        "file.go",
      ])

      const ruleStringRes = await ruleTool.execute({ paths: "file1.go, file2.go" }, v2ToolContext())
      assert.deepEqual(JSON.parse(ruleStringRes.content).argv, [
        "delegate",
        "rule",
        "--format",
        "json",
        "--repo",
        worktree,
        "--",
        "file1.go",
        "file2.go",
      ])
    },
  )
})

test("v2 ocr-delegate-review and ocr-delegate commands render review intent with clean sentence boundaries", async () => {
  const module = await import("../dist/open-code-review.js")
  const { ctx, addedCommands, prompts } = stubV2Context({ directory: "/tmp/project" })
  await module.default.setup(ctx)

  const delegateReviewCmd = addedCommands.find((definition) => definition.name === "ocr-delegate-review")
  await delegateReviewCmd.execute({ sessionID: "session-test", prompt: { text: "my branch changes" }, delivery: "steer" })
  assert.match(prompts[0].text, /business context: my branch changes\./)
  assert.match(prompts[0].text, /ocr_delegate_preview/)
  assert.match(prompts[0].text, /ocr_delegate_rule/)

  const delegateCmd = addedCommands.find((definition) => definition.name === "ocr-delegate")
  await delegateCmd.execute({ sessionID: "session-test", prompt: {}, delivery: "steer" })
  assert.doesNotMatch(prompts[1].text, /:\./)
  assert.doesNotMatch(prompts[1].text, /business context/)
  assert.match(prompts[1].text, /reasoning\. If no target is specified/)
})
