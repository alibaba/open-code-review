#!/usr/bin/env node

// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

"use strict";

const { spawn } = require("child_process");
const path = require("path");
const fs = require("fs");
const os = require("os");

const { isMainModule: isEntryPoint } = require("../scripts/runtime");
const { updateStatePaths } = require("../scripts/update-state");

const UPDATE_RUN = "run";
const UPDATE_FORWARD = "forward";
const COLOR_MODES = new Set(["auto", "always", "never"]);

// Maps a child process result to the launcher exit code.
// A child killed by a signal has status = null, which must not fall through
// to a clean 0 — pipelines gating on the exit code would read an OOM kill
// (or any signal death) as success. Conventional 128+signo is used instead.
function launcherExitCode(result) {
  if (result.signal) {
    return 128 + (os.constants.signals[result.signal] ?? 1);
  }
  return result.status ?? (result.error ? 1 : 0);
}

// Returns a signal handler that forwards the signal to a child process.
function forwardSignal(child, signal) {
  return () => {
    child.kill(signal);
  };
}

function installSignalHandlers(child, platform, signalTarget) {
  const handlers = [];
  function add(signal, handler) {
    handlers.push([signal, handler]);
    signalTarget.on(signal, handler);
  }

  // Windows sends console Ctrl+C to both attached processes. Keep the wrapper
  // alive so it can wait for the binary, but do not call child.kill("SIGINT"):
  // Node maps that operation to an abrupt TerminateProcess call on Windows.
  if (platform === "win32") {
    add("SIGINT", () => {});
  } else {
    for (const signal of ["SIGINT", "SIGTERM"]) {
      add(signal, forwardSignal(child, signal));
    }
  }

  return () => {
    for (const [signal, handler] of handlers) {
      signalTarget.removeListener(signal, handler);
    }
  };
}

// Classifies CLI arguments for the update command. `ocr update`, with optional
// global --color flags, is handled here so the npm copy can be upgraded without
// the native binary running; when update is followed by other arguments such as
// --help, the native binary handles the command. Both skip the background
// update check. Returns "run", "forward", or null for ordinary commands. A
// --color flag is only skipped when it carries a valid color mode; a malformed
// "--color update" stays an ordinary command so the native CLI reports the
// invalid value instead of the launcher running an update. On the "run" path
// the color flag is accepted but not applied: the launcher's npm update output
// is plain progress text. Forwarded invocations keep the flag for the native
// CLI.
function classifyUpdateInvocation(args) {
  function skipColorFlag(index) {
    const arg = args[index];
    if (typeof arg !== "string") return null;
    if (arg === "--color") {
      const value = args[index + 1];
      return COLOR_MODES.has(value) ? index + 2 : null;
    }
    if (arg.startsWith("--color=")) {
      return COLOR_MODES.has(arg.slice("--color=".length)) ? index + 1 : null;
    }
    return index;
  }

  let index = 0;
  while (index < args.length) {
    if (args[index] === "update") {
      let rest = index + 1;
      while (rest < args.length) {
        const next = skipColorFlag(rest);
        if (next === null || next === rest) return UPDATE_FORWARD;
        rest = next;
      }
      return UPDATE_RUN;
    }
    const next = skipColorFlag(index);
    if (next === null || next === index) return null;
    index = next;
  }
  return null;
}

// True when this file is the process entry point, including when it is loaded
// under a symlinked argv[1] (the usual global npm bin/ocr link).
function isMainModule() {
  return isEntryPoint(module, __filename);
}

module.exports = {
  launcherExitCode,
  forwardSignal,
  installSignalHandlers,
  classifyUpdateInvocation,
  isMainModule,
};

if (!isMainModule()) {
  // Required as a module (tests); the launcher body below must not run.
  return;
}

const args = process.argv.slice(2);
const updateProbe = process.env.OCR_UPDATE_PHASE === "probe";
const updateInvocation = updateProbe ? null : classifyUpdateInvocation(args);

// The update branch must run before the platform/package/version modules are
// required: a missing or corrupt package.json or native binary is exactly the
// state an update repairs, so loading them first would prevent `ocr update`
// from running.
if (updateInvocation === UPDATE_RUN) {
  let code = 1;
  try {
    const { runExplicitUpdate } = require("../scripts/update.js");
    code = runExplicitUpdate({ entry: __filename, node: process.execPath });
  } catch (err) {
    console.error(`Error: ${(err && err.message) || String(err)}`);
  }
  process.exitCode = code;
  return;
}

const { resolveNativeBinary } = require("../scripts/platform");
const { version: packageVersion } = require("../package.json");
const { shouldShowUpdateHint } = require("../scripts/version");

const resolved = resolveNativeBinary();
if (!resolved) {
  console.error(
    "[ERROR] OpenCodeReview binary not found. Run: npm install -g @alibaba-group/open-code-review"
  );
  process.exit(1);
}
const binaryPath = resolved.path;

// Ordinary commands keep the cached update hint and the background update
// check. Both are skipped for update invocations: the explicit command either
// runs the npm update itself or forwards update --help to the native binary.
// OCR_UPDATE_PHASE=probe marks the version probes run by the update flow so
// they never re-enter the update logic, even through a symlinked entry point.
if (updateInvocation === null && !updateProbe) {
  // The launcher only needs the state paths for the cached hint and the
  // cooldown timestamp; it does not load scripts/update.js on every command.
  // updateStatePaths() lives in a dependency-free module, and a corrupt
  // install (the state `ocr update` repairs) must not break ordinary commands.
  let statePaths = null;
  try {
    statePaths = updateStatePaths();
  } catch (_) {}

  if (statePaths) {
    try {
      const hint = JSON.parse(fs.readFileSync(statePaths.hintFile, "utf8"));
      if (hint.pkg && shouldShowUpdateHint(hint.version, packageVersion)) {
        console.error(
          `\x1b[33m[ocr] A new version (v${hint.version}) is available. Run to update:\x1b[0m\n` +
          `\x1b[33m  ocr update\x1b[0m\n`
        );
      } else {
        fs.unlinkSync(statePaths.hintFile);
      }
    } catch (_) {}

    if (!process.env.OCR_NO_UPDATE) {
      try {
        const cooldownMs =
          (parseInt(process.env.OCR_UPDATE_INTERVAL, 10) || 18) * 60 * 1000;

        let shouldCheck = true;
        try {
          const mt = fs.statSync(statePaths.tsFile).mtimeMs;
          if (Date.now() - mt < cooldownMs) shouldCheck = false;
        } catch (_) {}

        if (shouldCheck) {
          const updateScript = path.join(__dirname, "..", "scripts", "update.js");
          const child = spawn(process.execPath, [updateScript], {
            detached: true,
            stdio: "ignore",
            env: Object.assign({}, process.env, { OCR_NO_UPDATE: "1" }),
          });
          // A detached background check is best-effort: a spawn failure must
          // never turn an ordinary command into an unhandled error event.
          child.on("error", () => {});
          child.unref();
        }
      } catch (_) {}
    }
  }
}

// OCR_UPDATE_PHASE=probe only tells this launcher to skip its own update
// logic. Do not leak the marker to the native binary and its children, which
// would suppress their update handling for the lifetime of the command.
const childEnv = Object.assign({}, process.env);
if (updateProbe) delete childEnv.OCR_UPDATE_PHASE;
const child = spawn(binaryPath, args, {
  stdio: "inherit",
  env: childEnv,
});

const removeSignalHandlers = installSignalHandlers(
  child,
  process.platform,
  process
);

let settled = false;
function settle(result) {
  if (settled) return;
  settled = true;
  removeSignalHandlers();
  process.exitCode = launcherExitCode(result);
}

// Spawn failures surface through "error", not "close" alone. Setting
// exitCode lets a piped diagnostic drain before the wrapper terminates.
child.on("error", (err) => {
  console.error(`[ERROR] Failed to start ${binaryPath}: ${err.message}`);
  settle({ error: err });
});

child.on("close", (code, signal) => {
  settle({ status: code, signal: signal });
});
