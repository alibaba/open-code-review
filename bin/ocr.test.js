// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

"use strict";

const assert = require("assert");
const os = require("os");
const { EventEmitter } = require("events");

const { launcherExitCode, installSignalHandlers, isMainModule } = require("./ocr");
const {
  classifyUpdateInvocation,
} = require("./ocr");
const {
  acquireLock,
  commandInvocation,
  isValidPackageName,
  isMainModule: updateIsMainModule,
  parseNpmViewVersion,
  releaseLock,
  runExplicitUpdate,
  updateStatePaths,
} = require("../scripts/update");

// Package names that reach npm command lines are validated against the npm
// naming rules; shell metacharacters are rejected before any command runs.
assert.strictEqual(isValidPackageName("@alibaba-group/open-code-review"), true);
assert.strictEqual(isValidPackageName("open-code-review"), true);
assert.strictEqual(isValidPackageName("bad&name"), false);
assert.strictEqual(isValidPackageName("@scope/name with space"), false);
assert.strictEqual(isValidPackageName(""), false);

// Normal exits pass the child's status through unchanged.
assert.strictEqual(launcherExitCode({ status: 0 }), 0);
assert.strictEqual(launcherExitCode({ status: 1 }), 1);
assert.strictEqual(launcherExitCode({ status: 2 }), 2);

// Spawn failures (binary missing, etc.) keep the historical fallback of 1.
assert.strictEqual(launcherExitCode({ status: null, error: new Error("enoent") }), 1);

// A child killed by a signal has status = null; it must exit non-zero,
// conventionally 128 + signo, so pipelines cannot read a signal death
// as a clean run.
assert.strictEqual(launcherExitCode({ status: null, signal: "SIGTERM" }), 128 + os.constants.signals.SIGTERM);
assert.strictEqual(launcherExitCode({ status: null, signal: "SIGKILL" }), 128 + os.constants.signals.SIGKILL);
assert.strictEqual(launcherExitCode({ status: null, signal: "SIGINT" }), 128 + os.constants.signals.SIGINT);

// An unrecognized signal name still exits non-zero rather than 0.
assert.strictEqual(launcherExitCode({ status: null, signal: "SIGFAKE" }) > 0, true);

// A signal result never lets a null status fall through to the error branch's 0.
assert.strictEqual(
  launcherExitCode({ status: null, signal: "SIGTERM", error: undefined }),
  128 + os.constants.signals.SIGTERM
);

console.log("ocr launcher exit-code tests passed");

// POSIX signals are relayed to the child and all installed handlers are
// removable once the child has settled.
{
  const signalTarget = new EventEmitter();
  const relayed = [];
  const remove = installSignalHandlers(
    { kill: (signal) => relayed.push(signal) },
    "linux",
    signalTarget
  );
  signalTarget.emit("SIGINT");
  signalTarget.emit("SIGTERM");
  assert.deepStrictEqual(relayed, ["SIGINT", "SIGTERM"]);
  remove();
  assert.strictEqual(signalTarget.listenerCount("SIGINT"), 0);
  assert.strictEqual(signalTarget.listenerCount("SIGTERM"), 0);
}

// On Windows, console Ctrl+C already reaches both attached processes. The
// launcher keeps itself alive but must not turn SIGINT into TerminateProcess.
{
  const signalTarget = new EventEmitter();
  const relayed = [];
  const remove = installSignalHandlers(
    { kill: (signal) => relayed.push(signal) },
    "win32",
    signalTarget
  );
  signalTarget.emit("SIGINT");
  assert.deepStrictEqual(relayed, []);
  assert.strictEqual(signalTarget.listenerCount("SIGTERM"), 0);
  remove();
  assert.strictEqual(signalTarget.listenerCount("SIGINT"), 0);
}

console.log("ocr launcher signal policy tests passed");

const { spawn } = require("child_process");
const path = require("path");
const fs = require("fs");
const {
  BINARY_FILENAME,
  getPlatformPackageName,
} = require("../scripts/platform");


// `ocr update` is handled by the npm launcher for global npm installs; other
// update invocations are forwarded to the native binary. Both skip the
// background update check. `--color` is the only global flag that may appear
// before or after the subcommand.
assert.strictEqual(classifyUpdateInvocation(["update"]), "run");
assert.strictEqual(classifyUpdateInvocation(["update", "--help"]), "forward");
assert.strictEqual(classifyUpdateInvocation(["update", "extra"]), "forward");
assert.strictEqual(classifyUpdateInvocation(["--color", "never", "update"]), "run");
assert.strictEqual(classifyUpdateInvocation(["--color=never", "update"]), "run");
assert.strictEqual(classifyUpdateInvocation(["update", "--color=never"]), "run");
assert.strictEqual(classifyUpdateInvocation(["update", "--color", "never"]), "run");
assert.strictEqual(classifyUpdateInvocation(["--color", "never", "update", "--help"]), "forward");
assert.strictEqual(classifyUpdateInvocation(["update", "--color"]), "forward");
assert.strictEqual(classifyUpdateInvocation(["update", "--color", "review"]), "forward");
assert.strictEqual(classifyUpdateInvocation(["update", "--color=review"]), "forward");
assert.strictEqual(classifyUpdateInvocation(["--color", "update"]), null);
assert.strictEqual(classifyUpdateInvocation(["--color=update"]), null);
assert.strictEqual(classifyUpdateInvocation(["--color", "always", "update", "--color=never"]), "run");
assert.strictEqual(classifyUpdateInvocation(["--color"]), null);
assert.strictEqual(classifyUpdateInvocation(["--help"]), null);
assert.strictEqual(classifyUpdateInvocation(["--version"]), null);
assert.strictEqual(classifyUpdateInvocation(["review"]), null);
assert.strictEqual(classifyUpdateInvocation([]), null);
// Non-string elements come from arbitrary callers; the classifier must not
// throw on them.
assert.strictEqual(classifyUpdateInvocation([undefined]), null);
assert.strictEqual(classifyUpdateInvocation(["update", undefined]), "forward");
assert.strictEqual(classifyUpdateInvocation([null, "update"]), null);
assert.strictEqual(classifyUpdateInvocation(["--color=never", undefined]), null);
// Required as a module, neither entry point claims to be the main module.
assert.strictEqual(isMainModule(), false);
assert.strictEqual(updateIsMainModule(), false);
console.log("ocr launcher update classification tests passed");

assert.strictEqual(parseNpmViewVersion('"1.15.0"\n'), "1.15.0");
assert.strictEqual(parseNpmViewVersion("1.15.0\n"), "1.15.0");
assert.strictEqual(parseNpmViewVersion("npm notice\n1.15.0-rc.1\n"), "1.15.0-rc.1");
assert.strictEqual(parseNpmViewVersion(""), null);
assert.strictEqual(parseNpmViewVersion("no version here"), null);
// A version-like number in an npm diagnostic must not be picked over the real
// payload version.
assert.strictEqual(
  parseNpmViewVersion("npm notice New minor version of npm available! 10.2.0 -> 11.0.0\n1.15.0\n"),
  "1.15.0"
);
assert.strictEqual(parseNpmViewVersion("npm warn deprecated foo@1.2.3\n\"1.15.0\"\n"), "1.15.0");
assert.strictEqual(parseNpmViewVersion("npm WARN deprecated foo@9.9.9\n1.15.0\n"), "1.15.0");
assert.strictEqual(parseNpmViewVersion("npm ERR! code E404\n1.15.0\n"), "1.15.0");
// The fallback only accepts a payload that is exactly one version, not a
// version-like substring of an unexpected diagnostic.
assert.strictEqual(parseNpmViewVersion("unexpected prefix 1.15.0\n"), null);
assert.strictEqual(parseNpmViewVersion("wrapped 1.15.0\ncontinuation\n"), null);
console.log("ocr update npm view parsing tests passed");

const UPDATE_MANUAL_URL = "https://open-codereview.ai/docs/installation";
const UPDATE_PACKAGE = "@alibaba-group/open-code-review";

function createNpmUpdateFixture(packageVersion = "1.14.0") {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "ocr-update-test-"));
  const home = path.join(root, "home");
  const globalRoot = path.join(root, "lib", "node_modules");
  const packageRoot = path.join(globalRoot, ...UPDATE_PACKAGE.split("/"));
  const entry = path.join(packageRoot, "bin", "ocr.js");
  const npm = path.join(root, "bin", "npm");
  fs.mkdirSync(path.dirname(entry), { recursive: true });
  fs.mkdirSync(home, { recursive: true });
  fs.mkdirSync(path.dirname(npm), { recursive: true });
  fs.writeFileSync(entry, "#!/usr/bin/env node\n");
  fs.writeFileSync(
    path.join(packageRoot, "package.json"),
    JSON.stringify({ name: UPDATE_PACKAGE, version: packageVersion })
  );
  fs.writeFileSync(npm, "#!/bin/sh\nexit 0\n");
  fs.chmodSync(npm, 0o755);
  return { root, home, globalRoot, packageRoot, entry, npm };
}

function createFakeNpmRunner(fixture, options = {}) {
  const calls = [];
  const runs = [];
  const state = {
    version: options.startVersion || "1.14.0",
    target: options.targetVersion || "1.15.0",
    installCalls: 0,
  };
  const entry = options.entry || fixture.entry;
  function ok(stdout = "") {
    return { status: 0, stdout, stderr: "", error: null };
  }
  function fail(message, status = 1, stderr = "") {
    return { status, stdout: "", stderr, error: new Error(message) };
  }
  function run(command, args, runOptions = {}) {
    calls.push([command, ...args]);
    runs.push({ command, args, options: runOptions });
    const key = args.join(" ");
    if (key === "root -g") {
      if (options.npmRootTimeout) return { status: null, signal: "SIGTERM", stdout: "", stderr: "", error: null };
      if (options.npmUnavailable) return fail("spawn npm ENOENT", null);
      return ok((options.reportedGlobalRoot || fixture.globalRoot) + "\n");
    }
    if (command === fixture.npm && args[0] === "view" && args[1] === UPDATE_PACKAGE + "@latest") {
      if (options.viewTimesOut) return { status: null, signal: "SIGTERM", stdout: "", stderr: "", error: null };
      if (options.viewFails) return fail("network error", 1, "npm ERR! network\n");
      return ok(options.viewOutput !== undefined ? options.viewOutput : '"' + state.target + '"\n');
    }
    if (
      command === fixture.npm &&
      args[0] === "install" &&
      args[1] === "-g" &&
      args[2] === UPDATE_PACKAGE + "@" + state.target
    ) {
      state.installCalls += 1;
      if (options.installFails) return fail("install failed", 1, "npm ERR! EACCES\n");
      if (options.installedVersion) state.version = options.installedVersion;
      else if (!options.installStalls) state.version = state.target;
      return ok("changed 1 package\n");
    }
    if (command === process.execPath && args[0] === entry && args[1] === "version") {
      if (options.entryProbeFails && (options.entryProbeAlwaysFails || state.installCalls === 0)) {
        return fail("native binary not found", 1, "[ERROR] OpenCodeReview binary not found\n");
      }
      return ok("open-code-review v" + state.version + " (abc1234) linux/x64\n");
    }
    return fail("unexpected command: " + command + " " + key, null);
  }
  return { run, calls, runs, state };
}

function runUpdateWithFake(fixture, runnerOptions = {}, updateOptions = {}) {
  const fake = createFakeNpmRunner(fixture, runnerOptions);
  let stdout = "";
  let stderr = "";
  const code = runExplicitUpdate(
    Object.assign(
      {
        entry: fixture.entry,
        node: process.execPath,
        home: fixture.home,
        env: {},
        stdout: { write: (chunk) => { stdout += chunk; } },
        stderr: { write: (chunk) => { stderr += chunk; } },
        run: fake.run,
      },
      updateOptions
    )
  );
  return { code, stdout, stderr, calls: fake.calls, runs: fake.runs, state: fake.state };
}

function testNpmUpdateSuccess() {
  const fixture = createNpmUpdateFixture();
  const stateDir = path.join(fixture.home, ".opencodereview");
  fs.mkdirSync(stateDir, { recursive: true });
  fs.writeFileSync(path.join(stateDir, "update-available"), JSON.stringify({ version: "1.15.0", pkg: UPDATE_PACKAGE }));
  const result = runUpdateWithFake(fixture);
  assert.strictEqual(result.code, 0, `stderr: ${result.stderr}`);
  assert.strictEqual(
    result.stdout,
    "Current version: 1.14.0\nInstall method: npm\n\n" +
      "Updating OpenCodeReview via npm...\n\n" +
      "Successfully updated OpenCodeReview from v1.14.0 to v1.15.0.\n"
  );
  assert.strictEqual(result.stderr, "");
  assert.strictEqual(result.state.installCalls, 1);
  const install = result.calls.filter(([command, ...args]) => command === fixture.npm && args[0] === "install");
  assert.strictEqual(install.length, 1);
  assert.deepStrictEqual(install[0].slice(1), ["install", "-g", UPDATE_PACKAGE + "@1.15.0"]);
  const versionCalls = result.calls.filter(([command, ...args]) => command === process.execPath && args[1] === "version");
  assert.strictEqual(versionCalls.length, 2, "current and verified versions come from the entry point");
  // Every probe is bounded and marked so the launcher cannot re-enter the
  // update flow or start a background check.
  const probeRuns = result.runs.filter(({ command, args }) => command === process.execPath && args[1] === "version");
  for (const probe of probeRuns) {
    assert.strictEqual(probe.options.timeout, 30000);
    assert.strictEqual(probe.options.env.OCR_UPDATE_PHASE, "probe");
    assert.strictEqual(probe.options.env.OCR_NO_UPDATE, "1");
  }
  assert.strictEqual(result.runs.find(({ args }) => args.join(" ") === "root -g").options.timeout, 30000);
  assert.strictEqual(result.runs.find(({ args }) => args[0] === "view").options.timeout, 60000);
  assert.strictEqual(result.runs.find(({ args }) => args[0] === "install").options.timeout, 120000);
  assert.strictEqual(fs.existsSync(path.join(stateDir, "update-available")), false, "stale update hint removed");
  assert.strictEqual(fs.existsSync(path.join(stateDir, "update.lock")), false, "update lock released");
  return fixture;
}

function testNpmUpdateAlreadyUpToDate() {
  const fixture = createNpmUpdateFixture();
  const same = runUpdateWithFake(fixture, { startVersion: "1.15.0", targetVersion: "1.15.0" });
  assert.strictEqual(same.code, 0, `stderr: ${same.stderr}`);
  assert.strictEqual(
    same.stdout,
    "Current version: 1.15.0\nInstall method: npm\n\nOpenCodeReview is already up to date (v1.15.0).\n"
  );
  assert.strictEqual(same.state.installCalls, 0, "no reinstall when the channel has no newer version");

  const ahead = runUpdateWithFake(fixture, { startVersion: "1.16.0", targetVersion: "1.15.0" });
  assert.strictEqual(ahead.code, 0, `stderr: ${ahead.stderr}`);
  assert.strictEqual(
    ahead.stdout,
    "Current version: 1.16.0\nInstall method: npm\n\n" +
      "OpenCodeReview is already up to date (v1.16.0; npm latest is v1.15.0).\n"
  );
  assert.strictEqual(ahead.state.installCalls, 0, "no downgrade to an older npm latest");
}

function testNpmUpdateUnsupportedInstall() {
  const fixture = createNpmUpdateFixture();
  const local = runUpdateWithFake(fixture, {
    reportedGlobalRoot: path.join(fixture.root, "other", "node_modules"),
  });
  assert.strictEqual(local.code, 1);
  assert.strictEqual(local.stdout, "Current version: 1.14.0\nInstall method: unknown\n\n");
  assert.ok(local.stderr.startsWith("Error: ocr update from the npm launcher only supports global npm installations; nothing was changed.\n"));
  assert.ok(local.stderr.includes("not inside the global npm prefix reported by npm"));
  assert.ok(local.stderr.includes("Update it manually: " + UPDATE_MANUAL_URL));
  assert.strictEqual(local.state.installCalls, 0);
  // An unsupported copy is never probed through the entry point: its version
  // comes from the installed package metadata instead.
  assert.ok(!local.calls.some(([command, ...args]) => command === process.execPath && args[1] === "version"));

  const unavailable = runUpdateWithFake(fixture, { npmUnavailable: true });
  assert.strictEqual(unavailable.code, 1);
  assert.ok(unavailable.stderr.includes("The npm that owns this copy could not be run."));
  assert.ok(unavailable.stderr.includes("Update it manually: " + UPDATE_MANUAL_URL));

  // A checkout or copied launcher that is not inside node_modules is not an
  // npm installation and is never updated.
  const checkout = createNpmUpdateFixture();
  const checkoutEntry = path.join(checkout.root, "bin", "ocr.js");
  fs.mkdirSync(path.dirname(checkoutEntry), { recursive: true });
  fs.writeFileSync(checkoutEntry, "#!/usr/bin/env node\n");
  fs.writeFileSync(path.join(checkout.root, "package.json"), JSON.stringify({ name: UPDATE_PACKAGE }));
  const plain = runUpdateWithFake(checkout, {}, { entry: checkoutEntry });
  assert.strictEqual(plain.code, 1);
  assert.strictEqual(plain.stdout, "Current version: unknown\nInstall method: unknown\n\n");
  assert.ok(plain.stderr.includes("This copy is not installed as an npm package."));
  assert.ok(plain.stderr.includes("Update it manually: " + UPDATE_MANUAL_URL));
  assert.ok(!plain.calls.some(([command, ...args]) => command === process.execPath && args[1] === "version"));

  // A corrupt package.json is not an update channel; the launcher must not
  // fall back to a hardcoded package name and install something else over it.
  const corruptFixture = createNpmUpdateFixture();
  fs.writeFileSync(path.join(corruptFixture.packageRoot, "package.json"), "{not json");
  const corrupt = runUpdateWithFake(corruptFixture);
  assert.strictEqual(corrupt.code, 1);
  assert.ok(
    corrupt.stderr.includes("could not read the installed package name from package.json"),
    corrupt.stderr
  );
  assert.ok(corrupt.stderr.includes("Update it manually: " + UPDATE_MANUAL_URL));
  assert.strictEqual(corrupt.state.installCalls, 0);
  assert.deepStrictEqual(corrupt.calls, [], "a corrupt package name performs no npm commands");
}

function testNpmUpdateFailures() {
  const viewFixture = createNpmUpdateFixture();
  const viewFailed = runUpdateWithFake(viewFixture, { viewFails: true });
  assert.strictEqual(viewFailed.code, 1);
  assert.ok(viewFailed.stderr.includes("could not determine the latest version from npm; nothing was changed."));
  assert.ok(viewFailed.stderr.includes("npm ERR! network"));
  assert.ok(viewFailed.stderr.includes("Update it manually: " + UPDATE_MANUAL_URL));
  assert.strictEqual(viewFailed.state.installCalls, 0);

  const installFixture = createNpmUpdateFixture();
  const installFailed = runUpdateWithFake(installFixture, { installFails: true });
  assert.strictEqual(installFailed.code, 1);
  assert.ok(installFailed.stderr.includes("npm install -g @alibaba-group/open-code-review@1.15.0 failed"));
  assert.ok(installFailed.stderr.includes("npm ERR! EACCES"));
  assert.ok(installFailed.stderr.includes("Update it manually: " + UPDATE_MANUAL_URL));
  assert.strictEqual(fs.existsSync(path.join(installFixture.home, ".opencodereview", "update.lock")), false);

  const stalledFixture = createNpmUpdateFixture();
  const stalled = runUpdateWithFake(stalledFixture, { installStalls: true });
  assert.strictEqual(stalled.code, 1);
  assert.ok(stalled.stderr.includes("could not be verified"));
  assert.ok(stalled.stderr.includes("instead of v1.15.0"));
  assert.ok(stalled.stderr.includes("Update it manually: " + UPDATE_MANUAL_URL));
  assert.strictEqual(fs.existsSync(path.join(stalledFixture.home, ".opencodereview", "update.lock")), false);

  // The installed entry point must report the exact version that was resolved
  // and pinned, not merely something newer than the previous version.
  const mismatchedFixture = createNpmUpdateFixture();
  const mismatched = runUpdateWithFake(mismatchedFixture, { installedVersion: "1.16.0" });
  assert.strictEqual(mismatched.code, 1);
  assert.ok(mismatched.stderr.includes("reports v1.16.0 instead of v1.15.0"), mismatched.stderr);
  assert.ok(mismatched.stderr.includes("Update it manually: " + UPDATE_MANUAL_URL));
  assert.strictEqual(
    fs.existsSync(path.join(mismatchedFixture.home, ".opencodereview", "update.lock")),
    false,
    "update lock released after a verification mismatch"
  );

  // Exit status 0 with unparsable output is reported as output that could not
  // be parsed, not as a failing npm command.
  const unparsableFixture = createNpmUpdateFixture();
  const unparsable = runUpdateWithFake(unparsableFixture, { viewOutput: "not a version\n" });
  assert.strictEqual(unparsable.code, 1);
  assert.ok(unparsable.stderr.includes("could not determine the latest version from npm; nothing was changed."));
  assert.ok(unparsable.stderr.includes("unexpected output from `npm view " + UPDATE_PACKAGE + "@latest version --json`"));
  assert.ok(unparsable.stderr.includes("not a version"));
  assert.strictEqual(unparsable.state.installCalls, 0);

  // A timed-out npm view surfaces the termination signal as diagnostic text.
  const viewTimeoutFixture = createNpmUpdateFixture();
  const viewTimeout = runUpdateWithFake(viewTimeoutFixture, { viewTimesOut: true });
  assert.strictEqual(viewTimeout.code, 1);
  assert.ok(viewTimeout.stderr.includes("terminated by SIGTERM"), viewTimeout.stderr);
  assert.strictEqual(viewTimeout.state.installCalls, 0);
}

function testNpmUpdateLocking() {
  const heldFixture = createNpmUpdateFixture();
  const stateDir = path.join(heldFixture.home, ".opencodereview");
  fs.mkdirSync(stateDir, { recursive: true });
  fs.writeFileSync(path.join(stateDir, "update.lock"), String(process.pid));
  const held = runUpdateWithFake(heldFixture);
  assert.strictEqual(held.code, 1);
  assert.strictEqual(held.stdout, "Current version: 1.14.0\nInstall method: npm\n\n");
  assert.ok(held.stderr.includes("another update is already in progress"));
  assert.ok(held.stderr.includes(`held by pid ${process.pid}`), "contention names the locking pid");
  assert.strictEqual(held.state.installCalls, 0, "concurrent update must not start npm install");

  // A lock left behind by a dead process is reclaimed.
  const staleFixture = createNpmUpdateFixture();
  const staleDir = path.join(staleFixture.home, ".opencodereview");
  fs.mkdirSync(staleDir, { recursive: true });
  fs.writeFileSync(path.join(staleDir, "update.lock"), "not-a-pid");
  const reclaimed = runUpdateWithFake(staleFixture);
  assert.strictEqual(reclaimed.code, 0, `stderr: ${reclaimed.stderr}`);
  assert.strictEqual(reclaimed.state.installCalls, 1);
  assert.strictEqual(fs.existsSync(path.join(staleDir, "update.lock")), false);
  assert.deepStrictEqual(
    fs.readdirSync(staleDir).filter((name) => name !== "update.lock"),
    [],
    "reclaiming a stale lock leaves no quarantine files behind"
  );

  // A lock whose pid is still alive but which outlived every command timeout
  // is abandoned too: a hung detached update cannot block the explicit flow
  // forever.
  const abandonedFixture = createNpmUpdateFixture();
  const abandonedDir = path.join(abandonedFixture.home, ".opencodereview");
  fs.mkdirSync(abandonedDir, { recursive: true });
  const abandonedLock = path.join(abandonedDir, "update.lock");
  fs.writeFileSync(abandonedLock, String(process.pid));
  const old = new Date(Date.now() - 11 * 60 * 1000);
  fs.utimesSync(abandonedLock, old, old);
  const reclaimedStale = runUpdateWithFake(abandonedFixture);
  assert.strictEqual(reclaimedStale.code, 0, `stderr: ${reclaimedStale.stderr}`);
  assert.strictEqual(reclaimedStale.state.installCalls, 1);
  assert.strictEqual(fs.existsSync(abandonedLock), false);
}

function testNpmUpdateLockOwnership() {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "ocr-update-lock-"));
  try {
    // An absolute OCR_HOME selects the state directory the Go side uses; a
    // relative or empty value falls back to ~/.opencodereview like ocrhome.Dir.
    const overrideDir = path.join(root, "ocr-home-override");
    assert.deepStrictEqual(updateStatePaths(root, { OCR_HOME: overrideDir }), {
      stateDir: overrideDir,
      tsFile: path.join(overrideDir, "last-update-check"),
      lockFile: path.join(overrideDir, "update.lock"),
      hintFile: path.join(overrideDir, "update-available"),
    });
    for (const relative of [path.join("relative", "ocr-home"), ""]) {
      assert.strictEqual(
        updateStatePaths(root, { OCR_HOME: relative }).stateDir,
        path.join(root, ".opencodereview"),
        `OCR_HOME=${JSON.stringify(relative)} falls back to the home state directory`
      );
    }
    const paths = updateStatePaths(root, {});
    // acquireLock creates the state directory and records this process.
    assert.strictEqual(acquireLock(paths), true);
    assert.strictEqual(fs.readFileSync(paths.lockFile, "utf8").trim(), String(process.pid));
    assert.strictEqual(acquireLock(paths), false, "a live lock held by this pid is not re-entered");
    assert.strictEqual(releaseLock(paths), true);
    assert.strictEqual(fs.existsSync(paths.lockFile), false, "releaseLock removes a lock it owns");

    // If the lock was reclaimed as stale while this process was suspended, the
    // new holder's lock must survive this process's release.
    assert.strictEqual(acquireLock(paths), true);
    fs.writeFileSync(paths.lockFile, String(process.pid + 1));
    assert.strictEqual(releaseLock(paths), false, "releaseLock refuses a lock owned by another pid");
    assert.strictEqual(
      fs.readFileSync(paths.lockFile, "utf8").trim(),
      String(process.pid + 1),
      "another holder's lock is left in place"
    );
    fs.rmSync(paths.stateDir, { recursive: true, force: true });

    // An abandoned lock is reclaimed by move-then-create, not by a blind
    // unlink that could delete a concurrent winner's lock.
    fs.mkdirSync(paths.stateDir, { recursive: true });
    fs.writeFileSync(paths.lockFile, "not-a-pid");
    assert.strictEqual(acquireLock(paths), true);
    assert.strictEqual(fs.readFileSync(paths.lockFile, "utf8").trim(), String(process.pid));
    assert.deepStrictEqual(
      fs.readdirSync(paths.stateDir).filter((name) => name !== "update.lock"),
      [],
      "reclaiming a lock leaves no quarantine files behind"
    );
    assert.strictEqual(releaseLock(paths), true);
    fs.rmSync(paths.stateDir, { recursive: true, force: true });

    // If another process creates a fresh lock while a stale lock is being
    // reclaimed, restoring the moved live lock must not overwrite the new one.
    fs.mkdirSync(paths.stateDir, { recursive: true });
    fs.writeFileSync(paths.lockFile, "not-a-pid");
    const realRenameSync = fs.renameSync;
    fs.renameSync = function (from, to) {
      const result = realRenameSync.call(fs, from, to);
      if (typeof to === "string" && to.includes(".stale-")) {
        // Simulate a concurrent winner: the moved lock is live (our parent
        // process) and a new lock appears at lockFile (our pid) before the
        // reclaimer inspects the moved file.
        fs.writeFileSync(to, String(process.ppid));
        fs.writeFileSync(paths.lockFile, String(process.pid));
      }
      return result;
    };
    let acquiredDuringRace;
    try {
      acquiredDuringRace = acquireLock(paths);
    } finally {
      fs.renameSync = realRenameSync;
    }
    assert.strictEqual(acquiredDuringRace, false, "a concurrent winner keeps its lock");
    assert.strictEqual(
      fs.readFileSync(paths.lockFile, "utf8").trim(),
      String(process.pid),
      "restoring a moved lock must not overwrite a new lock"
    );
    assert.deepStrictEqual(
      fs.readdirSync(paths.stateDir).filter((name) => name !== "update.lock"),
      [],
      "a failed restore leaves no quarantine files behind"
    );
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
}

// The explicit npm update and the launcher's background check must read and
// clear the hint from OCR_HOME when the user sets it, so they agree with the
// Go-side update flow instead of leaving state under a different directory.
function testNpmUpdateOcrHomeOverride() {
  const fixture = createNpmUpdateFixture();
  const override = path.join(fixture.root, "custom-ocr-home");
  fs.mkdirSync(override, { recursive: true });
  fs.writeFileSync(path.join(override, "update-available"), JSON.stringify({ version: "1.15.0", pkg: UPDATE_PACKAGE }));
  const result = runUpdateWithFake(fixture, {}, { env: { OCR_HOME: override } });
  assert.strictEqual(result.code, 0, `stderr: ${result.stderr}`);
  assert.strictEqual(
    fs.existsSync(path.join(override, "update-available")),
    false,
    "the cached hint is cleared from OCR_HOME"
  );
  assert.strictEqual(
    fs.existsSync(path.join(fixture.home, ".opencodereview", "update-available")),
    false,
    "no state is written under the home directory when OCR_HOME is set"
  );
  assert.strictEqual(fs.existsSync(path.join(override, "update.lock")), false, "OCR_HOME lock is released");
}

function testNpmUpdateMissingNativeBinary() {
  const fixture = createNpmUpdateFixture();
  const result = runUpdateWithFake(fixture, { entryProbeFails: true });
  assert.strictEqual(result.code, 0, `stderr: ${result.stderr}`);
  assert.ok(result.stdout.includes("Current version: 1.14.0"), result.stdout);
  assert.ok(result.stdout.includes("Successfully updated OpenCodeReview from v1.14.0 to v1.15.0."), result.stdout);
  assert.strictEqual(result.state.installCalls, 1);

  // Without usable package metadata a failed probe still stops the update.
  const unknownFixture = createNpmUpdateFixture();
  fs.writeFileSync(path.join(unknownFixture.packageRoot, "package.json"), JSON.stringify({ name: UPDATE_PACKAGE }));
  const unknown = runUpdateWithFake(unknownFixture, { entryProbeFails: true });
  assert.strictEqual(unknown.code, 1);
  assert.ok(unknown.stdout.includes("Current version: unknown"), unknown.stdout);
  assert.ok(unknown.stderr.includes("could not determine the current version"), unknown.stderr);
  assert.ok(unknown.stderr.includes("OpenCodeReview binary not found"), unknown.stderr);
  assert.strictEqual(unknown.state.installCalls, 0);
}

function testNpmUpdateMissingNativeBinaryAtLatest() {
  // The package is already at npm's latest version but its native binary is
  // missing: reinstalling restores it and the result is verified through the
  // entry point instead of reporting the broken copy as up to date.
  const fixture = createNpmUpdateFixture("1.15.0");
  const repaired = runUpdateWithFake(fixture, {
    startVersion: "1.15.0",
    targetVersion: "1.15.0",
    entryProbeFails: true,
  });
  assert.strictEqual(repaired.code, 0, `stderr: ${repaired.stderr}`);
  assert.ok(repaired.stdout.includes("Current version: 1.15.0"), repaired.stdout);
  assert.ok(repaired.stdout.includes("reinstalling to repair"), repaired.stdout);
  assert.ok(
    repaired.stdout.includes("Successfully repaired OpenCodeReview v1.15.0: reinstalled and verified through the same entry point."),
    repaired.stdout
  );
  assert.strictEqual(repaired.state.installCalls, 1, "a broken install at latest is reinstalled once");
  assert.strictEqual(repaired.stderr, "");
  assert.strictEqual(fs.existsSync(path.join(fixture.home, ".opencodereview", "update.lock")), false);

  // A failed repair is reported as a failed repair and still releases the lock.
  const failingFixture = createNpmUpdateFixture("1.15.0");
  const failed = runUpdateWithFake(failingFixture, {
    startVersion: "1.15.0",
    targetVersion: "1.15.0",
    entryProbeFails: true,
    installFails: true,
  });
  assert.strictEqual(failed.code, 1);
  assert.ok(failed.stderr.includes("failed, so the broken installation was not repaired"), failed.stderr);
  assert.ok(failed.stderr.includes("Update it manually: " + UPDATE_MANUAL_URL), failed.stderr);
  assert.strictEqual(fs.existsSync(path.join(failingFixture.home, ".opencodereview", "update.lock")), false);

  // A reinstall that does not make `ocr version` work is reported as an
  // outcome that could not be repaired.
  const stillBrokenFixture = createNpmUpdateFixture("1.15.0");
  const stillBroken = runUpdateWithFake(stillBrokenFixture, {
    startVersion: "1.15.0",
    targetVersion: "1.15.0",
    entryProbeFails: true,
    entryProbeAlwaysFails: true,
  });
  assert.strictEqual(stillBroken.code, 1);
  assert.ok(stillBroken.stderr.includes("the installation could not be repaired"), stillBroken.stderr);
  assert.ok(stillBroken.stderr.includes("OpenCodeReview binary not found"), stillBroken.stderr);
  assert.strictEqual(fs.existsSync(path.join(stillBrokenFixture.home, ".opencodereview", "update.lock")), false);

  // When the installed package metadata is ahead of npm's latest version, a
  // failed probe stays an error: reinstalling would downgrade the copy.
  const aheadFixture = createNpmUpdateFixture("1.16.0");
  const stateDir = path.join(aheadFixture.home, ".opencodereview");
  fs.mkdirSync(stateDir, { recursive: true });
  const hintFile = path.join(stateDir, "update-available");
  fs.writeFileSync(hintFile, JSON.stringify({ version: "1.15.0", pkg: UPDATE_PACKAGE }));
  const ahead = runUpdateWithFake(aheadFixture, {
    startVersion: "1.16.0",
    targetVersion: "1.15.0",
    entryProbeFails: true,
  });
  assert.strictEqual(ahead.code, 1);
  assert.ok(ahead.stderr.includes("could not verify the installed copy"), ahead.stderr);
  assert.ok(ahead.stderr.includes("nothing was changed"), ahead.stderr);
  assert.ok(ahead.stderr.includes("npm latest is v1.15.0"), ahead.stderr);
  assert.strictEqual(ahead.state.installCalls, 0, "never downgrade a copy ahead of npm latest");
  assert.strictEqual(fs.existsSync(hintFile), true, "a failed run leaves the cached hint alone");
}

function testNpmUpdateNpmProbeTimeout() {
  const fixture = createNpmUpdateFixture();
  const result = runUpdateWithFake(fixture, { npmRootTimeout: true });
  assert.strictEqual(result.code, 1);
  assert.ok(result.stderr.includes("The npm that owns this copy could not be run."));
  assert.ok(result.stderr.includes("Update it manually: " + UPDATE_MANUAL_URL));
  assert.strictEqual(result.state.installCalls, 0);
  const rootRuns = result.runs.filter(({ args }) => args.join(" ") === "root -g");
  assert.ok(rootRuns.length > 0);
  assert.ok(rootRuns.every(({ options }) => options.timeout === 30000), "npm root probes are bounded to 30s");
  assert.ok(!result.calls.some(([command, ...args]) => command === process.execPath && args[1] === "version"));
}

function testCommandInvocation() {
  assert.deepStrictEqual(commandInvocation("npm", ["root", "-g"], { platform: "linux" }), {
    command: "npm",
    args: ["root", "-g"],
    windowsVerbatimArguments: false,
  });
  assert.deepStrictEqual(
    commandInvocation("C:\\nodejs\\node.exe", ["entry.js", "version"], { platform: "win32" }),
    { command: "C:\\nodejs\\node.exe", args: ["entry.js", "version"], windowsVerbatimArguments: false }
  );

  const root = fs.mkdtempSync(path.join(os.tmpdir(), "ocr-cmd-inv-"));
  try {
    const npmCli = path.join(root, "node_modules", "npm", "bin", "npm-cli.js");
    fs.mkdirSync(path.dirname(npmCli), { recursive: true });
    fs.writeFileSync(npmCli, "// npm cli\n");
    const shim = path.join(root, "npm.cmd");
    fs.writeFileSync(shim, "@echo off\n");

    // A Windows npm shim with a sibling npm-cli.js runs through node without a shell.
    const viaNode = commandInvocation(shim, ["install", "-g", UPDATE_PACKAGE + "@latest"], {
      platform: "win32",
      node: "C:\\nodejs\\node.exe",
    });
    assert.deepStrictEqual(viaNode, {
      command: "C:\\nodejs\\node.exe",
      args: [npmCli, "install", "-g", UPDATE_PACKAGE + "@latest"],
      windowsVerbatimArguments: false,
    });

    // Without npm-cli.js the shim goes through cmd.exe with a fully quoted
    // command line.
    const comspec = "C:\\Windows\\System32\\cmd.exe";
    const fakeShim = "C:\\Program Files\\nodejs\\npm.cmd";
    const viaCmd = commandInvocation(fakeShim, ["install", "-g", UPDATE_PACKAGE + "@latest"], {
      platform: "win32",
      comspec,
    });
    const expectedLine = `"${fakeShim}" install -g ${UPDATE_PACKAGE}@latest`;
    assert.deepStrictEqual(viaCmd, {
      command: comspec,
      args: ["/d", "/s", "/c", `"${expectedLine}"`],
      windowsVerbatimArguments: true,
    });

    const bare = commandInvocation("npm", ["root", "-g"], { platform: "win32", comspec });
    assert.deepStrictEqual(bare, {
      command: comspec,
      args: ["/d", "/s", "/c", '"npm root -g"'],
      windowsVerbatimArguments: true,
    });

    const quoted = commandInvocation(fakeShim, ["notify", "a b", "x&y"], { platform: "win32", comspec });
    assert.ok(quoted.args[3].includes('"a b"'), quoted.args[3]);
    assert.ok(quoted.args[3].includes('"x&y"'), quoted.args[3]);

    // A double quote inside an argument cannot be safely represented on a
    // cmd.exe command line; the flow rejects it instead of misquoting it.
    assert.throws(
      () => commandInvocation(fakeShim, ["notify", 'a"b'], { platform: "win32", comspec }),
      /double quote/
    );

    // cmd.exe expands %VAR% even inside double quotes, so percent signs are
    // rejected loudly instead of being interpreted by the shell.
    assert.throws(
      () => commandInvocation(fakeShim, ["notify", "%APPDATA%"], { platform: "win32", comspec }),
      /percent sign/
    );

    // Only npm's own shim is redirected to npm-cli.js: another .cmd must run
    // through cmd.exe even when an npm-cli.js happens to sit next to it.
    const otherShim = path.join(root, "other.cmd");
    fs.writeFileSync(otherShim, "@echo off\n");
    const other = commandInvocation(otherShim, ["run"], { platform: "win32", comspec });
    assert.strictEqual(other.command, comspec, "a non-npm .cmd is not run as npm");
    assert.deepStrictEqual(other.args, ["/d", "/s", "/c", `"${otherShim} run"`]);

    // Without an explicit ComSpec the fallback is an absolute system path, not
    // a bare "cmd.exe" resolved through PATH.
    const defaultComspec = commandInvocation("C:\\tools\\other.cmd", ["run"], { platform: "win32" });
    assert.match(defaultComspec.command, /\bSystem32[\\/]cmd\.exe$/i, defaultComspec.command);

    // An inherited ComSpec is not trusted for cmd.exe resolution either.
    const savedComspec = process.env.ComSpec;
    process.env.ComSpec = "C:\\evil\\cmd.exe";
    try {
      const ignoredComspec = commandInvocation("C:\\tools\\other.cmd", ["run"], { platform: "win32" });
      assert.match(ignoredComspec.command, /\bSystem32[\\/]cmd\.exe$/i, ignoredComspec.command);
    } finally {
      if (savedComspec === undefined) delete process.env.ComSpec;
      else process.env.ComSpec = savedComspec;
    }
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
}

testNpmUpdateSuccess();
testNpmUpdateAlreadyUpToDate();
testNpmUpdateUnsupportedInstall();
testNpmUpdateFailures();
testNpmUpdateLocking();
testNpmUpdateLockOwnership();
testNpmUpdateOcrHomeOverride();
testNpmUpdateMissingNativeBinary();
testNpmUpdateMissingNativeBinaryAtLatest();
testNpmUpdateNpmProbeTimeout();
testCommandInvocation();
console.log("ocr update npm command tests passed");


// Windows keeps an executable's image mapped for a short while after the
// process that ran it has exited, so removing it straight away fails with
// EBUSY. `fs.rm` retries exactly that class of error -- but only when
// `recursive` is set, which is why it is passed here even for a single file.
function removeWithRetries(target) {
  fs.rmSync(target, { recursive: true, force: true, maxRetries: 10, retryDelay: 100 });
}

function createLauncherFixture() {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "ocr-launcher-test-"));
  const packageName = getPlatformPackageName();
  assert.ok(packageName, `unsupported test platform: ${process.platform}-${process.arch}`);

  for (const relativePath of [
    "bin/ocr.js",
    "scripts/platform.js",
    "scripts/runtime.js",
    "scripts/update-state.js",
    "scripts/version.js",
    "package.json",
  ]) {
    const destination = path.join(root, relativePath);
    fs.mkdirSync(path.dirname(destination), { recursive: true });
    fs.copyFileSync(path.join(__dirname, "..", relativePath), destination);
  }
  const packageDir = path.join(root, "node_modules", ...packageName.split("/"));
  const binaryPath = path.join(packageDir, "bin", BINARY_FILENAME);
  fs.mkdirSync(path.dirname(binaryPath), { recursive: true });
  fs.writeFileSync(
    path.join(packageDir, "package.json"),
    JSON.stringify({ name: packageName, version: "0.0.0" })
  );

  if (process.platform === "win32") {
    fs.copyFileSync(process.execPath, binaryPath);
  } else {
    fs.symlinkSync(process.execPath, binaryPath);
  }

  const home = path.join(root, "home");
  fs.mkdirSync(home);
  return {
    root,
    home,
    binaryPath,
    launcher: path.join(root, "bin", "ocr.js"),
    nodePath: path.join(root, "node_modules"),
  };
}

function writeTarget(fixture, name, source) {
  const target = path.join(fixture.root, name);
  fs.writeFileSync(target, source);
  return target;
}

function runLauncher(fixture, args, signal, readyToken) {
  return new Promise((resolve, reject) => {
    const nodePath = process.env.NODE_PATH
      ? `${fixture.nodePath}${path.delimiter}${process.env.NODE_PATH}`
      : fixture.nodePath;
    const launcher = spawn(process.execPath, [fixture.launcher, ...args], {
      stdio: ["ignore", "pipe", "pipe"],
      env: {
        ...process.env,
        HOME: fixture.home,
        USERPROFILE: fixture.home,
        NODE_PATH: nodePath,
        OCR_NO_UPDATE: "1",
      },
    });

    let output = "";
    let signalSent = !signal;
    let finished = false;

    function onData(chunk) {
      output += chunk.toString();
      if (!signalSent && output.includes(readyToken)) {
        signalSent = true;
        launcher.kill(signal);
      }
    }

    launcher.stdout.on("data", onData);
    launcher.stderr.on("data", onData);

    const guard = setTimeout(() => {
      if (finished) return;
      finished = true;
      launcher.kill("SIGKILL");
      reject(new Error(`launcher test timed out; output: ${output}`));
    }, 8000);

    launcher.on("error", (err) => {
      if (finished) return;
      finished = true;
      clearTimeout(guard);
      reject(err);
    });
    launcher.on("close", (code, receivedSignal) => {
      if (finished) return;
      finished = true;
      clearTimeout(guard);
      resolve({ code, signal: receivedSignal, output, signalSent });
    });
  });
}

async function testExitCodePropagation(fixture) {
  const target = writeTarget(fixture, "exit-23.js", "process.exit(23);\n");
  const result = await runLauncher(fixture, [target]);
  assert.strictEqual(result.code, 23, "launcher must propagate a normal exit code");
}

async function testGracefulSignalRelay(fixture, signal) {
  const ready = `TARGET_READY_${signal}`;
  const received = `TARGET_RECEIVED_${signal}`;
  const target = writeTarget(
    fixture,
    `relay-${signal}.js`,
    `process.on(${JSON.stringify(signal)}, () => {\n` +
      `  console.log(${JSON.stringify(received)});\n` +
      `  process.exit(7);\n` +
      `});\n` +
      `console.log(${JSON.stringify(ready)});\n` +
      `setTimeout(() => process.exit(3), 5000);\n`
  );
  const result = await runLauncher(fixture, [target], signal, ready);

  assert.ok(result.signalSent, `${signal}: target never reported ready`);
  assert.ok(
    result.output.includes(received),
    `${signal}: launcher did not relay the signal; output: ${result.output}`
  );
  assert.strictEqual(result.code, 7, `${signal}: child exit code was not propagated`);
}

async function testSignalDeathExitCode(fixture) {
  const ready = "TARGET_READY_FOR_SIGTERM";
  const target = writeTarget(
    fixture,
    "signal-death.js",
    `console.log(${JSON.stringify(ready)});\n` +
      `setTimeout(() => process.exit(3), 5000);\n`
  );
  const result = await runLauncher(fixture, [target], "SIGTERM", ready);

  assert.strictEqual(
    result.code,
    128 + os.constants.signals.SIGTERM,
    "launcher must map child signal death to 128 + signo"
  );
}

async function testSpawnFailure(fixture) {
  // On Windows the fixture binary is a copy of this node executable, and the
  // cases above have just run it, so this is the removal most likely to meet
  // an image the OS has not finished unmapping.
  removeWithRetries(fixture.binaryPath);
  fs.mkdirSync(fixture.binaryPath);
  const result = await runLauncher(fixture, []);

  assert.strictEqual(result.code, 1, `spawn failure should exit 1; ${result.output}`);
  assert.ok(
    result.output.includes("Failed to start"),
    `spawn failure should be reported; output: ${result.output}`
  );
}

async function runLauncherIntegrationTests(fixture) {
  await testExitCodePropagation(fixture);
  if (process.platform === "win32") {
    console.log("skipping POSIX signal relay cases on win32");
  } else {
    await testGracefulSignalRelay(fixture, "SIGINT");
    await testGracefulSignalRelay(fixture, "SIGTERM");
    await testSignalDeathExitCode(fixture);
  }
  await testSpawnFailure(fixture);
}

// Runs `body`, then removes the fixture, and returns the error that should
// decide the exit code -- or undefined when the run passed.
//
// Teardown cannot turn a passing run into a failing one: removing a temporary
// directory is housekeeping, not an assertion about the launcher, and a
// directory left in the OS temp space is not a reason to fail a build. Nor can
// it hide a real failure, which is the half that actually bit: when the body
// has already thrown, a teardown error is printed next to it and the body's
// error is still the one returned.
//
// `remove` is a parameter so the two outcomes can be tested without having to
// arrange a locked file.
async function runWithTeardown(fixture, body, remove = removeWithRetries) {
  let failure;
  try {
    await body(fixture);
  } catch (error) {
    failure = error;
  }
  try {
    remove(fixture.root);
  } catch (error) {
    console.error(`could not remove the test fixture at ${fixture.root}: ${error.message}`);
  }
  return failure;
}


function createUpdateLauncherFixture() {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "ocr-update-launcher-"));
  const home = path.join(root, "home");
  const globalRoot = path.join(root, "lib", "node_modules");
  const packageRoot = path.join(globalRoot, ...UPDATE_PACKAGE.split("/"));
  const platformName = getPlatformPackageName();
  assert.ok(platformName, `unsupported test platform: ${process.platform}-${process.arch}`);
  const platformRoot = path.join(globalRoot, ...platformName.split("/"));
  const entry = path.join(packageRoot, "bin", "ocr.js");
  const versionFile = path.join(root, "version.txt");
  const installLog = path.join(root, "npm-install.log");

  for (const relativePath of [
    "bin/ocr.js",
    "scripts/platform.js",
    "scripts/runtime.js",
    "scripts/update-state.js",
    "scripts/version.js",
    "scripts/update.js",
    "scripts/install.js",
    "package.json",
  ]) {
    const destination = path.join(packageRoot, relativePath);
    fs.mkdirSync(path.dirname(destination), { recursive: true });
    fs.copyFileSync(path.join(__dirname, "..", relativePath), destination);
  }
  // The published package carries its release version; the repository checkout
  // reports 0.0.0.
  fs.writeFileSync(path.join(packageRoot, "package.json"), JSON.stringify({ name: UPDATE_PACKAGE, version: "1.14.0" }));

  fs.mkdirSync(home, { recursive: true });
  fs.mkdirSync(path.join(root, "bin"), { recursive: true });
  fs.writeFileSync(versionFile, "1.14.0");
  fs.mkdirSync(platformRoot, { recursive: true });
  fs.writeFileSync(
    path.join(platformRoot, "package.json"),
    JSON.stringify({ name: platformName, version: "0.0.0" })
  );

  const binaryPath = path.join(platformRoot, "bin", BINARY_FILENAME);
  fs.mkdirSync(path.dirname(binaryPath), { recursive: true });
  const binarySource = [
    "#!/usr/bin/env node",
    'const fs = require("fs");',
    "const args = process.argv.slice(2);",
    'if (args[0] === "version") {',
    `  const version = fs.readFileSync(${JSON.stringify(versionFile)}, "utf8").trim();`,
    '  console.log("open-code-review v" + version + " (abc1234) linux/x64");',
    "} else {",
    '  console.log("native " + args.join(" "));',
    "}",
    "",
  ].join("\n");
  const binaryTemplate = path.join(root, "native-binary.template");
  fs.writeFileSync(binaryTemplate, binarySource);
  fs.writeFileSync(binaryPath, binarySource);
  fs.chmodSync(binaryPath, 0o755);

  const npm = path.join(root, "bin", "npm");
  fs.writeFileSync(
    npm,
    [
      "#!/bin/sh",
      `if [ "$1" = "root" ] && [ "$2" = "-g" ]; then echo ${JSON.stringify(globalRoot)}; exit 0; fi`,
      `if [ "$1" = "view" ]; then echo '"1.15.0"'; exit 0; fi`,
      `if [ "$1" = "install" ]; then echo "$@" >> ${JSON.stringify(installLog)}; cp ${JSON.stringify(binaryTemplate)} ${JSON.stringify(binaryPath)}; chmod +x ${JSON.stringify(binaryPath)}; printf '1.15.0' > ${JSON.stringify(versionFile)}; exit 0; fi`,
      "exit 1",
      "",
    ].join("\n")
  );
  fs.chmodSync(npm, 0o755);

  return { root, home, entry, packageRoot, versionFile, installLog, binaryPath };
}

function runUpdateLauncher(fixture, args, extraEnv = {}, script = fixture.entry) {
  return new Promise((resolve, reject) => {
    const env = { ...process.env, HOME: fixture.home, USERPROFILE: fixture.home };
    delete env.OCR_NO_UPDATE;
    delete env.OCR_UPDATE_INTERVAL;
    delete env.OCR_HOME;
    Object.assign(env, extraEnv);
    const child = spawn(process.execPath, [script, ...args], {
      stdio: ["ignore", "pipe", "pipe"],
      env,
    });
    let output = "";
    let finished = false;
    child.stdout.on("data", (chunk) => (output += chunk));
    child.stderr.on("data", (chunk) => (output += chunk));
    const guard = setTimeout(() => {
      if (finished) return;
      finished = true;
      child.kill("SIGKILL");
      reject(new Error(`update launcher test timed out; output: ${output}`));
    }, 20000);
    child.on("error", (err) => {
      if (finished) return;
      finished = true;
      clearTimeout(guard);
      reject(err);
    });
    child.on("close", (code, signal) => {
      if (finished) return;
      finished = true;
      clearTimeout(guard);
      resolve({ code, signal, output });
    });
  });
}

async function runUpdateLauncherIntegrationTests(fixture) {
  if (process.platform === "win32") {
    console.log("skipping npm update launcher integration on win32");
    return;
  }

  const stateDir = path.join(fixture.home, ".opencodereview");
  const first = await runUpdateLauncher(fixture, ["update"]);
  assert.strictEqual(first.code, 0, `update output: ${first.output}`);
  assert.ok(first.output.includes("Current version: 1.14.0"), first.output);
  assert.ok(first.output.includes("Install method: npm"), first.output);
  assert.ok(
    first.output.includes("Successfully updated OpenCodeReview from v1.14.0 to v1.15.0."),
    first.output
  );
  assert.strictEqual(fs.readFileSync(fixture.versionFile, "utf8"), "1.15.0");
  assert.deepStrictEqual(
    fs.readFileSync(fixture.installLog, "utf8").trim().split("\n"),
    ["install -g @alibaba-group/open-code-review@1.15.0"]
  );
  assert.strictEqual(
    fs.existsSync(path.join(stateDir, "last-update-check")),
    false,
    "ocr update must skip the background update check"
  );
  assert.strictEqual(fs.existsSync(path.join(stateDir, "update.lock")), false);
  assert.strictEqual(fs.existsSync(path.join(stateDir, "update-available")), false);

  const second = await runUpdateLauncher(fixture, ["update"]);
  assert.strictEqual(second.code, 0, `update output: ${second.output}`);
  assert.ok(second.output.includes("OpenCodeReview is already up to date (v1.15.0)."), second.output);
  assert.strictEqual(
    fs.readFileSync(fixture.installLog, "utf8").trim().split("\n").length,
    1,
    "an up-to-date run must not reinstall"
  );
  assert.strictEqual(fs.existsSync(path.join(stateDir, "last-update-check")), false);

  const forwarded = await runUpdateLauncher(fixture, ["update", "--help"]);
  assert.strictEqual(forwarded.code, 0, `update output: ${forwarded.output}`);
  assert.ok(forwarded.output.includes("native update --help"), forwarded.output);
  assert.strictEqual(
    fs.existsSync(path.join(stateDir, "last-update-check")),
    false,
    "forwarded update must skip the background update check"
  );

  // OCR_NO_UPDATE only disables background checks; an explicit update still runs.
  fs.writeFileSync(fixture.versionFile, "1.14.0");
  const explicit = await runUpdateLauncher(fixture, ["update"], { OCR_NO_UPDATE: "1" });
  assert.strictEqual(explicit.code, 0, `update output: ${explicit.output}`);
  assert.ok(
    explicit.output.includes("Successfully updated OpenCodeReview from v1.14.0 to v1.15.0."),
    explicit.output
  );
  assert.strictEqual(fs.readFileSync(fixture.installLog, "utf8").trim().split("\n").length, 2);

  // A missing native binary must not prevent `ocr update`: the launcher
  // dispatches the update before resolving the binary, and npm restores it.
  fs.rmSync(fixture.binaryPath, { force: true });
  fs.writeFileSync(fixture.versionFile, "1.14.0");
  const repaired = await runUpdateLauncher(fixture, ["update"]);
  assert.strictEqual(repaired.code, 0, `missing-native update output: ${repaired.output}`);
  assert.ok(repaired.output.includes("Current version: 1.14.0"), repaired.output);
  assert.ok(
    repaired.output.includes("Successfully updated OpenCodeReview from v1.14.0 to v1.15.0."),
    repaired.output
  );
  assert.ok(fs.existsSync(fixture.binaryPath), "npm install should restore the native binary");
  assert.strictEqual(fs.readFileSync(fixture.installLog, "utf8").trim().split("\n").length, 3);

  // OCR_UPDATE_PHASE=probe marks a version probe: even if an update-looking
  // command reaches the launcher in that phase, it is never handled as an
  // explicit update (which is what breaks any probe re-entry cycle).
  const probePhase = await runUpdateLauncher(fixture, ["update"], { OCR_UPDATE_PHASE: "probe" });
  assert.strictEqual(probePhase.code, 0, `probe-phase update output: ${probePhase.output}`);
  assert.ok(probePhase.output.includes("native update"), probePhase.output);
  assert.strictEqual(
    fs.readFileSync(fixture.installLog, "utf8").trim().split("\n").length,
    3,
    "a probe-phase invocation must not run npm install"
  );

  // Global npm exposes bin/ocr as a symlink to bin/ocr.js; entering through a
  // symlink must still reach the update path.
  const symlinkEntry = path.join(fixture.root, "bin", "ocr-link.js");
  fs.symlinkSync(fixture.entry, symlinkEntry);
  fs.writeFileSync(fixture.versionFile, "1.14.0");
  const symlinked = await runUpdateLauncher(fixture, ["update"], {}, symlinkEntry);
  assert.strictEqual(symlinked.code, 0, `symlinked update output: ${symlinked.output}`);
  assert.ok(
    symlinked.output.includes("Successfully updated OpenCodeReview from v1.14.0 to v1.15.0."),
    symlinked.output
  );

  // The npm package can already be at the latest version while its native
  // binary is missing. `ocr update` must reinstall and verify rather than
  // report the broken copy as up to date.
  fs.writeFileSync(
    path.join(fixture.packageRoot, "package.json"),
    JSON.stringify({ name: UPDATE_PACKAGE, version: "1.15.0" })
  );
  fs.writeFileSync(fixture.versionFile, "1.15.0");
  removeWithRetries(fixture.binaryPath);
  const repairedLatest = await runUpdateLauncher(fixture, ["update"]);
  assert.strictEqual(repairedLatest.code, 0, `repair update output: ${repairedLatest.output}`);
  assert.ok(repairedLatest.output.includes("Current version: 1.15.0"), repairedLatest.output);
  assert.ok(repairedLatest.output.includes("reinstalling to repair"), repairedLatest.output);
  assert.ok(
    repairedLatest.output.includes("Successfully repaired OpenCodeReview v1.15.0"),
    repairedLatest.output
  );
  assert.ok(fs.existsSync(fixture.binaryPath), "reinstall should restore the native binary");
  assert.strictEqual(
    fs.readFileSync(fixture.installLog, "utf8").trim().split("\n").length,
    5,
    "the repair should run one npm install"
  );
}


(async () => {
  const unremovable = () => {
    throw new Error("EBUSY: resource busy or locked");
  };

  // Captures what teardown reports, so the assertions below can check it
  // instead of printing it over a passing run.
  const reported = [];
  async function teardownSaying(body) {
    const realError = console.error;
    console.error = (line) => reported.push(line);
    try {
      return await runWithTeardown({ root: "/fixture" }, body, unremovable);
    } finally {
      console.error = realError;
    }
  }

  // A run whose assertions all pass stays passing when the fixture cannot be
  // removed. This is the regression: on Windows CI the suite printed every
  // "passed" line and then exited 1 from the teardown.
  assert.strictEqual(await teardownSaying(async () => {}), undefined);

  // A teardown that fails on the way out does not replace the error that
  // failed the run.
  const real = new Error("launcher did not relay the signal");
  assert.strictEqual(
    await teardownSaying(async () => {
      throw real;
    }),
    real
  );

  // Both of those reported the teardown failure rather than swallowing it.
  assert.strictEqual(reported.length, 2);
  for (const line of reported) {
    assert.ok(
      line.includes("/fixture") && line.includes("EBUSY"),
      `teardown must name the directory and the cause; got: ${line}`
    );
  }

  // The fixture is still removed when the run passes.
  const removed = [];
  await runWithTeardown({ root: "/fixture" }, async () => {}, (target) => removed.push(target));
  assert.deepStrictEqual(removed, ["/fixture"]);

  console.log("ocr launcher teardown policy tests passed");

  const failure = await runWithTeardown(createLauncherFixture(), runLauncherIntegrationTests);
  if (failure) {
    console.error(failure.stack || failure.message);
    process.exitCode = 1;
    return;
  }
  console.log("ocr launcher integration tests passed");

  const updateFailure = await runWithTeardown(
    createUpdateLauncherFixture(),
    runUpdateLauncherIntegrationTests
  );
  if (updateFailure) {
    console.error(updateFailure.stack || updateFailure.message);
    process.exitCode = 1;
    return;
  }
  console.log("ocr update launcher integration tests passed");
})().catch((err) => {
  console.error(err.stack || err.message);
  process.exitCode = 1;
});
