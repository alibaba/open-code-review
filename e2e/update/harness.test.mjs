// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

// Regression checks for the update E2E harness itself: argument validation,
// scenario selection, registry shutdown, process cleanup, and render flags.
// Run with: node e2e/update/harness.test.mjs

import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import fs from "node:fs";
import http from "node:http";
import { createRequire } from "node:module";
import os from "node:os";
import path from "node:path";

import { LocalRegistry, REPO_ROOT, quoteWinToken, run, start, waitForExit, windowsCmdInvocation } from "./lib.mjs";
import { parseOcrVersion } from "./env.mjs";
import { errorMessage, parseArgs, requireScenarios, selectScenarios } from "./run.mjs";

const node = process.execPath;
const runScript = path.join(REPO_ROOT, "e2e", "update", "run.mjs");
const renderScript = path.join(REPO_ROOT, "e2e", "update", "render.mjs");

function delay(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

function httpGet(url, options = {}) {
  return new Promise((resolve, reject) => {
    const req = http.get(url, { agent: options.agent, timeout: 5000 }, (res) => {
      let body = "";
      res.on("data", (chunk) => (body += chunk));
      res.on("end", () => resolve({ status: res.statusCode, body }));
    });
    req.on("error", reject);
    req.on("timeout", () => req.destroy(new Error("request timed out")));
  });
}

function runNode(args) {
  return spawnSync(node, args, { cwd: REPO_ROOT, encoding: "utf8" });
}

// --- argument validation ---
assert.deepStrictEqual(parseArgs([]), { suite: "auto", old: "1.15.0", new: "1.16.0", workDir: null, only: null });
assert.strictEqual(parseArgs(["--suite", "npm"]).suite, "npm");
assert.throws(() => parseArgs(["--suite", "nmp"]), /unknown suite: nmp/);
assert.throws(() => parseArgs(["--suite"]), /missing value for --suite/);
assert.throws(() => parseArgs(["--only"]), /missing value for --only/);

// --- cmd.exe invocation construction is shared by run/start and rejects
// --- tokens cmd.exe cannot quote safely ---
const winInvocation = windowsCmdInvocation("npm", ["pack", "my file"], { cwd: "/tmp" });
assert.strictEqual(winInvocation.argv[0], "/d");
assert.strictEqual(winInvocation.argv[1], "/s");
assert.strictEqual(winInvocation.argv[2], "/c");
assert.strictEqual(winInvocation.argv[3], '"npm pack "my file""');
assert.strictEqual(winInvocation.options.windowsVerbatimArguments, true);
assert.strictEqual(winInvocation.options.cwd, "/tmp");
assert.throws(() => windowsCmdInvocation("npm", ['a"b']), /double quote or percent sign/);
assert.throws(() => windowsCmdInvocation("npm", ["100%"]), /double quote or percent sign/);

// --- a scenario throwing a non-Error still produces a readable FAIL line ---
assert.strictEqual(errorMessage(new Error("boom")), "boom");
assert.strictEqual(errorMessage("plain string"), "plain string");
assert.strictEqual(errorMessage(null), "null");

// --- scenario selection never silently selects nothing ---
const ctx = { oldVersion: "1.15.0", newVersion: "1.16.0", workDir: "/tmp/ocr-e2e-harness", dirs: {}, registry: null, artifacts: null };
const selected = (args, brew) => selectScenarios(parseArgs(args), ctx, brew);
assert.strictEqual(selected(["--suite", "npm"], false).length, 9, "npm suite selects its 9 scenarios");
assert.strictEqual(selected(["--suite", "all"], true).length, 16, "all suite selects 9 npm + 6 brew + 1 multi scenarios");
assert.strictEqual(selected(["--suite", "auto"], false).length, 9, "auto without Homebrew runs the npm suite");
assert.strictEqual(selected(["--suite", "auto"], true).length, 16, "auto with Homebrew runs every suite");
assert.throws(
  () => requireScenarios(parseArgs(["--suite", "npm", "--only", "no-such"]), selected(["--suite", "npm", "--only", "no-such"], false)),
  /no scenarios selected \(suite=npm, only=no-such\)/
);
assert.throws(
  () => requireScenarios(parseArgs(["--suite", "brew"]), selected(["--suite", "brew"], false)),
  /no scenarios selected \(suite=brew, only=none\)/
);

// The CLI must fail fast, before building artifacts, when nothing is selected.
const root = fs.mkdtempSync(path.join(os.tmpdir(), "ocr-e2e-harness-"));
try {
  const badSuite = runNode([runScript, "--suite", "nmp"]);
  assert.notStrictEqual(badSuite.status, 0, "an unknown --suite must fail");
  assert.match(badSuite.stderr, /unknown suite: nmp/);

  const emptyOnly = runNode([runScript, "--suite", "npm", "--only", "no-such-scenario", "--work-dir", path.join(root, "empty-run")]);
  assert.notStrictEqual(emptyOnly.status, 0, "an empty --only selection must fail instead of exiting 0");
  assert.match(emptyOnly.stderr, /no scenarios selected \(suite=npm, only=no-such-scenario\)/);
  assert.ok(!fs.existsSync(path.join(root, "empty-run", "bin")), "selection is validated before artifacts are built");
  assert.ok(fs.existsSync(path.join(root, "empty-run", ".ocr-e2e-workdir")), "the harness marks its own work directory");
  // A work directory created by the harness (marker present) can be reused.
  const reused = runNode([runScript, "--suite", "npm", "--only", "no-such-scenario", "--work-dir", path.join(root, "empty-run")]);
  assert.match(reused.stderr, /no scenarios selected/);
  assert.doesNotMatch(reused.stderr, /refusing to remove/);

  // A non-empty directory that was not created by the harness must not be wiped.
  const unsafeDir = path.join(root, "unsafe-workdir");
  fs.mkdirSync(unsafeDir, { recursive: true });
  fs.writeFileSync(path.join(unsafeDir, "keep.txt"), "do not delete\n");
  const unsafe = runNode([runScript, "--suite", "npm", "--work-dir", unsafeDir]);
  assert.notStrictEqual(unsafe.status, 0, "a non-empty work directory without the harness marker must be refused");
  assert.match(unsafe.stderr, /refusing to remove non-empty work directory/);
  assert.ok(fs.existsSync(path.join(unsafeDir, "keep.txt")), "unrelated directory contents are preserved");

  const emptyBrew = runNode([runScript, "--suite", "brew", "--only", "no-such-scenario", "--work-dir", path.join(root, "empty-brew")]);
  assert.notStrictEqual(emptyBrew.status, 0);
  assert.match(emptyBrew.stderr, /no scenarios selected \(suite=brew, only=no-such-scenario\)/);

  // --- local registry lifecycle ---
  const registry = new LocalRegistry({ tarballDir: root, brewDir: root });
  assert.throws(
    () =>
      registry.addPackage("@scope/pkg", {
        latest: "1.0.0",
        versions: { "1.0.0": { name: "@scope/pkg", version: "1.0.0", __tarball: "pkg-1.0.0.tgz" } },
      }),
    /start\(\) must be called before addPackage/,
    "addPackage fails loudly before the registry is listening"
  );
  await registry.start();
  registry.addPackage("@scope/pkg", {
    latest: "1.0.0",
    versions: {
      "1.0.0": {
        name: "@scope/pkg",
        version: "1.0.0",
        __tarball: "pkg-1.0.0.tgz",
        __shasum: "0".repeat(40),
        __integrity: "sha512-AAAA",
      },
    },
  });

  const malformed = await httpGet(`${registry.url}/%`);
  assert.strictEqual(malformed.status, 400, "a malformed percent-escape is a client error, not a 500");
  const unparseable = await httpGet(`${registry.url}//[`);
  assert.strictEqual(unparseable.status, 400, "an unparseable request target is a client error, not a 500");
  assert.strictEqual(unparseable.body, "malformed request path");
  const traversal = await httpGet(`${registry.url}/-/tarballs/${encodeURIComponent("../../package.json")}`);
  assert.strictEqual(traversal.status, 400, "a path traversal request is rejected");
  assert.strictEqual(traversal.body, "invalid file path");

  // npm keeps connections alive; stop() must not wait for keep-alive sockets.
  const agent = new http.Agent({ keepAlive: true });
  const ping = await httpGet(`${registry.url}/-/ping`, { agent });
  assert.strictEqual(ping.status, 200);
  const stopped = await Promise.race([
    registry.stop().then(() => "stopped"),
    delay(5000).then(() => "timeout"),
  ]);
  assert.strictEqual(stopped, "stopped", "registry.stop() returns while keep-alive sockets are open");
  agent.destroy();

  // --- killTree for non-detached and detached children ---
  const direct = start(node, ["-e", "setTimeout(() => {}, 30000)"]);
  await delay(100);
  direct.kill("SIGTERM");
  const directDone = await Promise.race([direct.done, delay(5000).then(() => null)]);
  assert.ok(directDone, "a non-detached child is terminated without signalling the harness process group");

  const detached = start(node, ["-e", "setTimeout(() => {}, 30000)"], { detached: true });
  await delay(100);
  detached.kill("SIGTERM");
  const detachedDone = await Promise.race([detached.done, delay(5000).then(() => null)]);
  assert.ok(detachedDone, "a detached child process group is terminated");

  // A child that does not exit is force-killed and reported as a timeout.
  const stubborn = start(node, ["-e", "process.on('SIGTERM', () => {}); setInterval(() => {}, 1000)"]);
  await delay(100);
  const timedOut = await waitForExit(stubborn, 1000, "stubborn child");
  assert.strictEqual(timedOut.timedOut, true, "waitForExit reports a child that does not exit in time");
  assert.match(timedOut.error.message, /stubborn child did not exit within 1000ms/);

  // run() force-kills a child that ignores SIGTERM when it times out instead of
  // leaving the process running after the timeout resolves.
  const timeoutDir = fs.mkdtempSync(path.join(os.tmpdir(), "ocr-run-timeout-"));
  try {
    const pidFile = path.join(timeoutDir, "pid");
    const stubbornRun = await run(
      node,
      [
        "-e",
        `require("fs").writeFileSync(${JSON.stringify(pidFile)}, String(process.pid)); process.on("SIGTERM", () => {}); setInterval(() => {}, 1000)`,
      ],
      { timeout: 2500 }
    );
    assert.strictEqual(stubbornRun.signal, "TIMEOUT", "run() reports a timed-out child");
    const trapPid = Number(fs.readFileSync(pidFile, "utf8"));
    let alive = true;
    for (let i = 0; i < 60; i += 1) {
      try {
        process.kill(trapPid, 0);
        await delay(50);
      } catch (_) {
        alive = false;
        break;
      }
    }
    assert.strictEqual(alive, false, "run() force-kills a child that ignores SIGTERM");
  } finally {
    fs.rmSync(timeoutDir, { recursive: true, force: true });
  }

  // Windows command tokens: embedded quotes and percent signs are rejected
  // instead of being misquoted or expanded by cmd.exe.
  assert.strictEqual(quoteWinToken("C:\\Program Files\\nodejs"), '"C:\\Program Files\\nodejs"');
  assert.throws(() => quoteWinToken('a"b'), /double quote/);
  assert.throws(() => quoteWinToken("%APPDATA%"), /percent sign/);
  assert.throws(() => quoteWinToken(""), /empty Windows command argument/);

  // Version parsing must reject a version that is only a prefix of a longer
  // token, matching the Go parser.
  assert.strictEqual(parseOcrVersion("open-code-review v1.15.0 (abc1234) linux/x64\n"), "1.15.0");
  assert.strictEqual(parseOcrVersion("open-code-review v1.15.0+build.1\n"), "1.15.0+build.1");
  assert.strictEqual(parseOcrVersion("open-code-review v1.15.0garbage\n"), null);
  assert.strictEqual(parseOcrVersion("open-code-review v1.15.0.4\n"), null);

  // Every static require in the published launcher and update modules must
  // resolve to a file the npm tarball actually ships; the E2E harness packs
  // exactly package.json's `files` list, so a missing entry ships a broken
  // install.
  const pkg = JSON.parse(fs.readFileSync(path.join(REPO_ROOT, "package.json"), "utf8"));
  const shipped = pkg.files || [];
  const isShipped = (relative) =>
    relative === "package.json" ||
    shipped.some((entry) => entry === relative || (entry.endsWith("/") && relative.startsWith(entry)));
  for (const file of ["bin/ocr.js", "scripts/update.js", "scripts/update-state.js"]) {
    const source = fs.readFileSync(path.join(REPO_ROOT, file), "utf8");
    for (const match of source.matchAll(/require\(["'](\.\.?\/[^"']+)["']\)/g)) {
      const base = path.posix.normalize(path.posix.join(path.posix.dirname(file), match[1]));
      const resolved = [base, base + ".js", base + ".json"].find((candidate) =>
        fs.existsSync(path.join(REPO_ROOT, candidate))
      );
      assert.ok(resolved, `${file} requires ${match[1]}, but no source file exists`);
      assert.ok(isShipped(resolved), `${file} requires ${resolved}, which package.json files does not ship`);
    }
  }

  // --- render.mjs argument validation and PNG warning ---
  const renderDir = path.join(root, "render");
  fs.mkdirSync(path.join(renderDir, "captures"), { recursive: true });
  fs.writeFileSync(path.join(renderDir, "captures", "demo.txt"), "$ ocr version\nexit=0\n");
  fs.writeFileSync(
    path.join(renderDir, "captures", "ansi.txt"),
    "\x1b[33m[ocr] A new version (v1.16.0) is available\x1b[0m\nline\twith\ttabs\x07\n"
  );

  const badWidth = runNode([renderScript, "--dir", renderDir, "--width", "abc"]);
  assert.notStrictEqual(badWidth.status, 0, "an invalid --width must fail");
  assert.match(badWidth.stderr, /--width must be an integer between 320 and 10000/);

  const badFlag = runNode([renderScript, "--dir", renderDir, "--pngg"]);
  assert.notStrictEqual(badFlag.status, 0, "an unknown render flag must fail instead of being ignored");
  assert.match(badFlag.stderr, /unknown argument: --pngg/);
  const missingDir = runNode([renderScript, "--dir"]);
  assert.notStrictEqual(missingDir.status, 0, "a missing --dir value must fail");
  assert.match(missingDir.stderr, /missing value for --dir/);

  let hasSharp = false;
  try {
    createRequire(import.meta.url)("sharp");
    hasSharp = true;
  } catch (_) {}
  const pngRun = runNode([renderScript, "--dir", renderDir, "--png"]);
  assert.strictEqual(pngRun.status, 0, pngRun.stderr);
  assert.ok(fs.existsSync(path.join(renderDir, "screenshots", "demo.svg")), "SVG is rendered");
  if (hasSharp) {
    assert.ok(fs.existsSync(path.join(renderDir, "screenshots", "demo.png")), "PNG is rendered when sharp is available");
  } else {
    assert.match(pngRun.stderr, /warning: --png requested but sharp is not available; rendering SVG only\./);
  }
  const ansiSvg = fs.readFileSync(path.join(renderDir, "screenshots", "ansi.svg"), "utf8");
  assert.ok(!/\x1b/.test(ansiSvg), "ANSI escape bytes are stripped from the rendered SVG");
  assert.ok(!ansiSvg.includes("[33m"), "ANSI color codes do not leak as literal text");
  assert.ok(ansiSvg.includes("[ocr] A new version (v1.16.0) is available"), "message text survives stripping");
  assert.ok(!/[\x00-\x08\x0b\x0c\x0e-\x1f]/.test(ansiSvg), "control characters are stripped from the SVG");
} finally {
  fs.rmSync(root, { recursive: true, force: true });
}

console.log("ocr update E2E harness tests passed");
