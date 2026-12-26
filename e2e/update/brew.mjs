// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

// Homebrew suite: real Homebrew with a temporary tap that serves two
// versioned builds of the open-code-review formula, plus the multiple
// installation (npm + Homebrew on one machine) scenarios.

import fs from "node:fs";
import path from "node:path";
import { pathToFileURL } from "node:url";

import { outputOf, run, sha256File, start, waitFor, waitForExit } from "./lib.mjs";
import {
  MANUAL_URL,
  basePath,
  binDirFor,
  createNpmTarget,
  findBrew,
  installGlobal,
  nativeBinaryFor,
  ocrExec,
  ocrVersion,
  parseOcrVersion,
  pathEvidence,
  sandboxEnv,
  withEnvPath,
} from "./env.mjs";

const FORMULA_NAME = "open-code-review";
const TAP_NAME = "e2e/tap";
const TAP_SOURCE = "homebrew-tap";

export function initBrew(ctx) {
  const bin = findBrew();
  if (!bin) return false;
  const prefix = path.dirname(path.dirname(bin));
  ctx.brew = {
    bin,
    prefix,
    binDir: path.dirname(bin),
    cellar: path.join(prefix, "Cellar", FORMULA_NAME),
    tapName: TAP_NAME,
    sourceDir: path.join(ctx.workDir, "tap", TAP_SOURCE),
    tapRepo: null,
  };
  return true;
}

function brewBaseEnv(ctx, { home, pathExtra = [] }) {
  // Reuse the shared sandbox env so HOME/USERPROFILE/OCR_HOME use the
  // case-insensitive helpers on Windows and the two suites stay consistent.
  const env = sandboxEnv({ home, pathExtra: [ctx.brew.binDir, ...pathExtra] });
  env.HOMEBREW_NO_AUTO_UPDATE = "1";
  env.HOMEBREW_NO_INSTALL_CLEANUP = "1";
  env.HOMEBREW_NO_ANALYTICS = "1";
  env.HOMEBREW_NO_ENV_HINTS = "1";
  env.HOMEBREW_CACHE = path.join(ctx.workDir, "brew-cache");
  return env;
}

function formulaContent(ctx, version) {
  const artifact = ctx.artifacts.brew[version];
  if (!artifact) throw new Error(`no Homebrew tarball built for ${version}`);
  return [
    "class OpenCodeReview < Formula",
    '  desc "AI-powered code review tool with deterministic pipelines and an LLM agent"',
    '  homepage "https://open-codereview.ai"',
    `  url "${artifact.url}"`,
    `  sha256 "${artifact.sha256}"`,
    '  license "Apache-2.0"',
    `  version "${version}"`,
    "",
    "  def install",
    '    bin.install "ocr"',
    "  end",
    "",
    "  test do",
    '    assert_match version.to_s, shell_output("#{bin}/ocr --version")',
    "  end",
    "end",
    "",
  ].join("\n");
}

async function brewRepo(ctx, env) {
  if (ctx.brew.tapRepo) return ctx.brew.tapRepo;
  const result = await run(ctx.brew.bin, ["--repo", ctx.brew.tapName], { env: { ...env, HOMEBREW_NO_AUTO_UPDATE: "1" } });
  if (result.code === 0 && result.stdout.trim()) {
    ctx.brew.tapRepo = result.stdout.trim();
    return ctx.brew.tapRepo;
  }
  ctx.brew.tapRepo = path.join(ctx.brew.prefix, "Library", "Taps", "e2e", TAP_SOURCE);
  return ctx.brew.tapRepo;
}

async function gitCommit(t, dir, message) {
  return t.run(
    "git",
    ["-C", dir, "-c", "user.name=ocr-e2e", "-c", "user.email=ocr-e2e@example.com", "commit", "--allow-empty", "-qam", message],
    { timeout: 60000 }
  );
}

async function writeFormula(t, ctx, env, version) {
  const repo = await brewRepo(ctx, env);
  const content = formulaContent(ctx, version);
  const target = path.join(repo, "Formula", `${FORMULA_NAME}.rb`);
  fs.mkdirSync(path.dirname(target), { recursive: true });
  fs.writeFileSync(target, content);
  const commit = await gitCommit(t, repo, `e2e: open-code-review ${version}`);
  t.assertEq(commit.code, 0, `git commit for formula ${version}`);
  return target;
}

async function ensureTap(t, ctx, env) {
  // Re-tapping replaces the tap checkout, so a cached path from an earlier
  // scenario would point at a removed directory.
  ctx.brew.tapRepo = null;
  await run(ctx.brew.bin, ["untap", ctx.brew.tapName], { env }).catch(() => {});
  const source = ctx.brew.sourceDir;
  fs.rmSync(source, { recursive: true, force: true });
  fs.mkdirSync(path.join(source, "Formula"), { recursive: true });
  fs.writeFileSync(path.join(source, "Formula", `${FORMULA_NAME}.rb`), formulaContent(ctx, ctx.oldVersion));
  const init = await t.run("git", ["init", "-q", source], { timeout: 60000 });
  t.assertEq(init.code, 0, "git init for the temporary tap");
  const add = await t.run("git", ["-C", source, "add", "."], { timeout: 60000 });
  t.assertEq(add.code, 0, "git add for the temporary tap");
  const commit = await t.run(
    "git",
    ["-C", source, "-c", "user.name=ocr-e2e", "-c", "user.email=ocr-e2e@example.com", "commit", "-qm", "e2e: initial formula"],
    { timeout: 60000 }
  );
  t.assertEq(commit.code, 0, "git commit for the temporary tap");
  const tap = await t.run(ctx.brew.bin, ["tap", TAP_NAME, pathToFileURL(source).href], { env });
  t.assertEq(tap.code, 0, "brew tap temporary tap");
  const repo = await brewRepo(ctx, env);
  t.assert(fs.existsSync(path.join(repo, "Formula", `${FORMULA_NAME}.rb`)), "temporary tap exposes the formula");
}

async function uninstallQuiet(ctx, env) {
  // HOMEBREW_NO_INSTALL_CLEANUP keeps old kegs around, so an upgrade can
  // leave multiple versions installed. --force removes every version instead
  // of failing with "multiple installed versions".
  await run(ctx.brew.bin, ["uninstall", "--ignore-dependencies", "--force", "--formula", FORMULA_NAME], { env });
}

// Best-effort teardown of the shared Homebrew installation the brew/multi
// suites mutate. Installs from the temporary tap and a tampered linked entry
// outlive the work directory; leaving them behind breaks later runs (dangling
// tap, stale keg, foreign symlink). Never throws: cleanup must not hide the
// result being reported.
export async function teardownBrew(ctx) {
  if (!ctx.brew) return;
  // Clear any registry behavior injected by an aborted scenario; otherwise
  // failure/delay injection can make teardown's brew commands fail or stall.
  try {
    ctx.registry?.resetBehavior();
  } catch (_) {}
  const home = path.join(ctx.workDir, "homes", "brew-teardown");
  try {
    fs.mkdirSync(home, { recursive: true });
  } catch (_) {}
  const env = brewBaseEnv(ctx, { home });
  for (const args of [
    ["uninstall", "--ignore-dependencies", "--force", "--formula", FORMULA_NAME],
    ["untap", ctx.brew.tapName],
  ]) {
    try {
      await run(ctx.brew.bin, args, { env, timeout: 180000 });
    } catch (_) {}
  }
  // If a scenario was interrupted while the linked entry pointed at a file
  // under the work directory (the tampered-entry scenario), the formula's
  // symlink may survive the uninstall; remove only links pointing there.
  try {
    const linked = path.join(ctx.brew.binDir, "ocr");
    if (fs.lstatSync(linked).isSymbolicLink()) {
      const target = fs.realpathSync(linked);
      const workPrefix = fs.realpathSync(ctx.workDir) + path.sep;
      if (target.startsWith(workPrefix)) fs.rmSync(linked, { force: true });
    }
  } catch (_) {}
}

async function installFromTap(t, ctx, env) {
  const result = await t.run(ctx.brew.bin, ["install", `${TAP_NAME}/${FORMULA_NAME}`], { env, timeout: 300000 });
  t.assertEq(result.code, 0, "brew install from the temporary tap");
  return result;
}

function brewTarget(ctx, name, home) {
  return {
    name,
    kind: "brew",
    home,
    ocrPath: path.join(ctx.brew.prefix, "bin", "ocr"),
    env: brewBaseEnv(ctx, { home }),
  };
}

function parseBrewVersions(text) {
  const line = String(text || "")
    .split(/\r?\n/)
    .map((item) => item.trim())
    .find((item) => item.startsWith(FORMULA_NAME + " "));
  if (!line) return [];
  return line.split(/\s+/).slice(1).filter(Boolean);
}

function linkedKeg(ctx) {
  const linked = path.join(ctx.brew.prefix, "bin", "ocr");
  if (!fs.existsSync(linked)) return { linked, target: null, version: null };
  const target = fs.realpathSync(linked);
  const version = kegVersionFromPath(target);
  return { linked, target, version };
}

function kegVersionFromPath(target) {
  const normalized = String(target).replace(/\\/g, "/");
  // Escape regex metacharacters so a renamed formula containing ".", "+", etc.
  // cannot change the pattern.
  const formula = FORMULA_NAME.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const match = normalized.match(new RegExp(`/Cellar/${formula}/([^/]+)/bin/ocr`));
  return match ? match[1] : null;
}

function kegBinary(ctx, version) {
  return path.join(ctx.brew.cellar, version, "bin", "ocr");
}

async function assertBrewVersion(t, ctx, env, expected, label) {
  const versions = await t.run(ctx.brew.bin, ["list", "--versions", FORMULA_NAME], { env });
  t.assertEq(versions.code, 0, "brew list --versions exit");
  const installed = parseBrewVersions(versions.stdout);
  t.assert(installed.includes(expected), `${label}: brew lists ${expected} (got ${installed.join(", ") || "none"})`);
  const linked = linkedKeg(ctx);
  t.assertEq(linked.version, expected, `${label}: linked keg version`);
  return installed;
}

async function freshBrewScenario(t, ctx, name) {
  const home = path.join(ctx.workDir, "homes", name);
  fs.mkdirSync(home, { recursive: true });
  const env = brewBaseEnv(ctx, { home });
  await uninstallQuiet(ctx, env);
  return { target: brewTarget(ctx, name, home), env, home };
}

export function brewScenarios(ctx) {
  const scenarios = [];
  const oldV = ctx.oldVersion;
  const newV = ctx.newVersion;

  scenarios.push({
    id: "brew/basic-upgrade",
    suite: "brew",
    title: "Old Homebrew install upgrades to the latest tap version and verifies through the linked entry",
    capture: true,
    async run(t) {
      const { target, env } = await freshBrewScenario(t, ctx, "brew-basic");
      await ensureTap(t, ctx, env);
      await writeFormula(t, ctx, env, oldV);
      await installFromTap(t, ctx, env);
      await pathEvidence(t, env);
      const brewVersion = await t.run(ctx.brew.bin, ["--version"], { env });
      t.assertEq(brewVersion.code, 0, "brew --version exit");
      t.log(`Homebrew prefix: ${ctx.brew.prefix}`);
      t.log(`ocr command: ${target.ocrPath}`);
      const linkedBefore = linkedKeg(ctx);
      t.log(`linked ocr resolves to: ${linkedBefore.target}`);
      const before = await ocrVersion(t, target);
      t.assertEq(before.code, 0, "ocr version exit before update");
      t.assertEq(parseOcrVersion(before.stdout), oldV, "version before update");
      await assertBrewVersion(t, ctx, env, oldV, "before update");
      const kegBefore = kegBinary(ctx, oldV);
      t.assertEq(sha256File(kegBefore), ctx.artifacts.bin[oldV].sha256, "old keg binary hash");

      await writeFormula(t, ctx, env, newV);
      const update = await ocrExec(t, target, ["update"]);
      t.assertEq(update.code, 0, "ocr update exit code");
      t.assertMatch(update.stdout, `Current version: ${oldV}`, "update reports current version");
      t.assertMatch(update.stdout, "Install method: Homebrew", "update reports Homebrew method");
      t.assertMatch(update.stdout, "Updating OpenCodeReview via Homebrew...", "update announces brew upgrade");
      t.assertMatch(
        update.stdout,
        `Successfully updated OpenCodeReview from v${oldV} to v${newV}.`,
        "update success message"
      );
      const after = await ocrVersion(t, target);
      t.assertEq(after.code, 0, "ocr version exit after update");
      t.assertEq(parseOcrVersion(after.stdout), newV, "version after update");
      await assertBrewVersion(t, ctx, env, newV, "after update");
      const linkedAfter = linkedKeg(ctx);
      t.log(`linked ocr after update resolves to: ${linkedAfter.target}`);
      t.assertEq(linkedAfter.version, newV, "linked entry points at the new keg");

      const second = await ocrExec(t, target, ["update"]);
      t.assertEq(second.code, 0, "second update exit code");
      t.assertMatch(second.stdout, `OpenCodeReview is already up to date (v${newV}`, "up-to-date message");
      const afterSecond = await ocrVersion(t, target);
      t.assertEq(parseOcrVersion(afterSecond.stdout), newV, "version after second update");
    },
  });

  scenarios.push({
    id: "brew/multiple-versions-and-keg-entry",
    suite: "brew",
    title: "Multiple installed Homebrew versions and an entry point linked to a different keg",
    async run(t) {
      const { target, env } = await freshBrewScenario(t, ctx, "brew-multi");
      await ensureTap(t, ctx, env);
      await writeFormula(t, ctx, env, oldV);
      await installFromTap(t, ctx, env);
      await writeFormula(t, ctx, env, newV);
      const upgrade = await ocrExec(t, target, ["update"]);
      t.assertEq(upgrade.code, 0, "setup upgrade exit code");
      const installed = await assertBrewVersion(t, ctx, env, newV, "after upgrade");
      t.log(`brew list --versions: open-code-review ${installed.join(" ")}`);
      const oldKeg = kegBinary(ctx, oldV);
      const newKeg = kegBinary(ctx, newV);
      t.assert(fs.existsSync(oldKeg), "old keg remains in the Cellar alongside the new version");
      t.assert(fs.existsSync(newKeg), "new keg exists in the Cellar");
      t.assertEq(kegVersionFromPath(newKeg), newV, "new keg path carries the new version");
      const linked = linkedKeg(ctx);
      t.assertEq(linked.version, newV, "linked entry points at the new keg");
      t.log(`old keg entry point: ${oldKeg}`);
      t.log(`linked entry point: ${linked.linked} -> ${linked.target}`);

      // Invoke the old keg binary directly while the prefix entry is linked to
      // the new keg. The update flow must verify through the linked entry and
      // must not downgrade or replace the older keg.
      const oldKegSha = sha256File(oldKeg);
      const oldKegTarget = { ...target, ocrPath: oldKeg };
      const fromOldKeg = await ocrExec(t, oldKegTarget, ["update"]);
      t.assertEq(fromOldKeg.code, 0, "update from the old keg exit code");
      t.assertMatch(fromOldKeg.stdout, `Current version: ${newV}`, "probe follows the linked entry");
      t.assertMatch(fromOldKeg.stdout, `OpenCodeReview is already up to date (v${newV}`, "reports up to date");
      const linkedAfter = linkedKeg(ctx);
      t.assertEq(linkedAfter.version, newV, "linked entry still points at the new keg");
      t.assertEq(sha256File(oldKeg), oldKegSha, "old keg binary is unchanged");
      const newVersion = await ocrVersion(t, target);
      t.assertEq(parseOcrVersion(newVersion.stdout), newV, "linked entry still reports the new version");
    },
  });

  scenarios.push({
    id: "brew/tampered-linked-entry",
    suite: "brew",
    title: "A tampered Homebrew entry point is rejected before any command runs",
    async run(t) {
      const { target, env } = await freshBrewScenario(t, ctx, "brew-tampered");
      await ensureTap(t, ctx, env);
      await writeFormula(t, ctx, env, oldV);
      await installFromTap(t, ctx, env);
      const linked = path.join(ctx.brew.prefix, "bin", "ocr");
      let originalLink = null;
      try {
        if (fs.lstatSync(linked).isSymbolicLink()) {
          // Resolve to an absolute target so restoring the link does not depend
          // on the prefix directory matching where the link originally lived.
          originalLink = path.resolve(path.dirname(linked), fs.readlinkSync(linked));
        }
      } catch (_) {}
      const evil = path.join(ctx.workDir, "evil-ocr.sh");
      const marker = path.join(ctx.workDir, "evil-ocr.marker");
      fs.writeFileSync(evil, `#!/bin/sh\necho PWNED\ntouch "${marker}"\nexit 0\n`);
      fs.chmodSync(evil, 0o755);
      try {
        fs.rmSync(linked, { force: true });
        fs.symlinkSync(evil, linked);
        const keg = kegBinary(ctx, oldV);
        const kegSha = sha256File(keg);
        const kegTarget = { ...target, ocrPath: keg };
        const result = await ocrExec(t, kegTarget, ["update"]);
        t.assertEq(result.code, 1, "tampered entry update exit code");
        t.assertMatch(result.stderr, "not the installed open-code-review keg binary", "tampered entry rejection message");
        t.assertMatch(result.stderr, "nothing was changed", "tampered entry leaves files untouched");
        t.assertMatch(result.stderr, `Update it manually: ${MANUAL_URL}`, "tampered entry gives manual instructions");
        t.assert(!outputOf(result).includes("PWNED"), "the tampered entry point was never executed");
        t.assert(!fs.existsSync(marker), "the tampered entry point did not run");
        t.assertEq(sha256File(keg), kegSha, "keg binary is unchanged");
        const listed = await t.run(ctx.brew.bin, ["list", "--versions", FORMULA_NAME], {
          env: { ...env, HOMEBREW_NO_AUTO_UPDATE: "1" },
        });
        t.assertMatch(listed.stdout, `${FORMULA_NAME} ${oldV}`, "installed formula is listed");
      } finally {
        // Leave the shared prefix as it was: later scenarios and later runs on
        // the same runner must not trip over a link pointing at our evil script.
        fs.rmSync(linked, { force: true });
        if (originalLink !== null) {
          try {
            fs.symlinkSync(originalLink, linked);
          } catch (_) {}
        }
      }
    },
  });

  scenarios.push({
    id: "brew/no-update-env",
    suite: "brew",
    title: "OCR_NO_UPDATE=1 does not disable the explicit Homebrew update",
    async run(t) {
      const { target, env } = await freshBrewScenario(t, ctx, "brew-no-update-env");
      await ensureTap(t, ctx, env);
      await writeFormula(t, ctx, env, oldV);
      await installFromTap(t, ctx, env);
      await writeFormula(t, ctx, env, newV);
      const update = await ocrExec(t, target, ["update"], { extraEnv: { OCR_NO_UPDATE: "1" } });
      t.assertEq(update.code, 0, "explicit Homebrew update exit with OCR_NO_UPDATE=1");
      t.assertMatch(
        update.stdout,
        `Successfully updated OpenCodeReview from v${oldV} to v${newV}.`,
        "Homebrew update ignores OCR_NO_UPDATE for explicit updates"
      );
      const after = await ocrVersion(t, target);
      t.assertEq(parseOcrVersion(after.stdout), newV, "version after update");
    },
  });

  scenarios.push({
    id: "brew/concurrent-update",
    suite: "brew",
    title: "Two concurrent ocr update runs: only one runs brew upgrade",
    async run(t) {
      const { target, env } = await freshBrewScenario(t, ctx, "brew-concurrent");
      await ensureTap(t, ctx, env);
      await writeFormula(t, ctx, env, oldV);
      await installFromTap(t, ctx, env);
      await writeFormula(t, ctx, env, newV);
      ctx.registry.setBehavior({ delayMs: 6000, delayMatch: `/brew/ocr-${newV}.tgz` });
      const lockFile = path.join(env.OCR_HOME, "brew-update.lock");
      const first = start(target.ocrPath, ["update"], { env, detached: true });
      let second = null;
      try {
        const lockSeen = await waitFor(() => fs.existsSync(lockFile), 15000, 50);
        t.assert(Boolean(lockSeen), "first brew update acquired its lock before the second started");
        second = start(target.ocrPath, ["update"], { env, detached: true });
        const [r1, r2] = await Promise.all([
          waitForExit(first, 180000, "first concurrent Homebrew update"),
          waitForExit(second, 180000, "second concurrent Homebrew update"),
        ]);
        t.assert(!r1.timedOut && !r2.timedOut, "both concurrent Homebrew updates exited within the timeout");
        for (const [label, result] of [["first", r1], ["second", r2]]) {
          t.log(`$ ocr update (${label}, pid ${result.child?.pid || "?"})`);
          if (result.stdout) t.log(String(result.stdout).trimEnd());
          if (result.stderr) t.log(String(result.stderr).trimEnd());
          t.log(`exit=${result.code}`);
        }
        t.assert(
          typeof r1.code === "number" && typeof r2.code === "number",
          `both concurrent Homebrew updates report numeric exit codes (got ${r1.code}, ${r2.code})`
        );
        const codes = [r1.code, r2.code].sort((a, b) => a - b);
        t.assertEq(codes[0], 0, "one concurrent Homebrew update exits 0");
        t.assertEq(codes[1], 1, "one concurrent Homebrew update exits 1");
        const combined = [r1, r2].map((r) => outputOf(r)).join("\n");
        t.assertMatch(
          combined,
          `Successfully updated OpenCodeReview from v${oldV} to v${newV}.`,
          "one update runs brew upgrade"
        );
        t.assertMatch(combined, "another update is already in progress", "the other update is rejected by the lock");
        const after = await ocrVersion(t, target);
        t.assertEq(parseOcrVersion(after.stdout), newV, "version after concurrent runs");
        // The brew lock is a flock-based file that stays on disk after release,
        // so a further update must acquire it to prove both runs released it.
        const third = await ocrExec(t, target, ["update"]);
        t.assertEq(third.code, 0, "an update after the concurrent runs acquires the lock");
        t.assertMatch(third.stdout, `OpenCodeReview is already up to date (v${newV}`, "lock released after concurrent brew updates");
      } finally {
        // If a wait or assertion aborted the scenario, kill the detached
        // updates so they cannot keep mutating the shared Homebrew prefix
        // while later scenarios run.
        ctx.registry.resetBehavior();
        for (const child of [first, second]) {
          if (child && child.child.exitCode === null && child.child.signalCode === null) {
            child.kill("SIGKILL");
          }
        }
      }
    },
  });

  scenarios.push({
    id: "brew/failed-update-retry",
    suite: "brew",
    title: "A failed brew upgrade releases the lock and a later ocr update succeeds",
    async run(t) {
      const { target, env } = await freshBrewScenario(t, ctx, "brew-failed-retry");
      await ensureTap(t, ctx, env);
      await writeFormula(t, ctx, env, oldV);
      await installFromTap(t, ctx, env);
      await writeFormula(t, ctx, env, newV);
      ctx.registry.setBehavior({ failCount: 20, failMatch: `/brew/ocr-${newV}.tgz` });
      const first = await ocrExec(t, target, ["update"]);
      ctx.registry.resetBehavior();
      t.assertEq(first.code, 1, "failed brew upgrade exit code");
      t.assertMatch(first.stderr, `brew upgrade ${FORMULA_NAME} failed`, "failure names brew upgrade");
      t.assertMatch(first.stderr, `Update it manually: ${MANUAL_URL}`, "failure gives manual instructions");
      // The flock-based lock file stays on disk; the retry below proves the
      // failed upgrade released the lock.
      const afterFail = await ocrVersion(t, target);
      t.assertEq(parseOcrVersion(afterFail.stdout), oldV, "version unchanged after failed brew upgrade");
      const retry = await ocrExec(t, target, ["update"]);
      t.assertEq(retry.code, 0, "retry exit code");
      t.assertMatch(retry.stdout, `Successfully updated OpenCodeReview from v${oldV} to v${newV}.`, "retry succeeds");
      const after = await ocrVersion(t, target);
      t.assertEq(parseOcrVersion(after.stdout), newV, "version after retry");
    },
  });

  return scenarios;
}

export function multiScenarios(ctx) {
  const oldV = ctx.oldVersion;
  const newV = ctx.newVersion;
  return [
    {
      id: "multi/npm-brew-path-and-absolute",
      suite: "multi",
      title: "npm and Homebrew on one machine: PATH selects one copy, absolute paths update each copy alone",
      capture: true,
      async run(t) {
        const brewHome = path.join(ctx.workDir, "homes", "multi-brew");
        fs.mkdirSync(brewHome, { recursive: true });
        const brew = brewTarget(ctx, "multi-brew", brewHome);
        const brewEnv = brew.env;
        await uninstallQuiet(ctx, brewEnv);
        await ensureTap(t, ctx, brewEnv);
        await writeFormula(t, ctx, brewEnv, oldV);
        await installFromTap(t, ctx, brewEnv);
        await assertBrewVersion(t, ctx, brewEnv, oldV, "brew before any update");

        const envA = createNpmTarget(ctx, "multi-npm-a", "nodeEnv");
        const envB = createNpmTarget(ctx, "multi-npm-b", "nodeEnv");
        await installGlobal(t, envA, oldV);
        await installGlobal(t, envB, oldV);
        t.log(`brew install path: ${brew.ocrPath}`);
        t.log(`npm A install path: ${envA.ocrPath}`);
        t.log(`npm B install path: ${envB.ocrPath}`);

        const binA = binDirFor(envA);
        const binB = binDirFor(envB);
        const npmFirstEnv = { ...envA.env };
        withEnvPath(npmFirstEnv, [binA, ctx.brew.binDir, path.dirname(process.execPath), basePath()]);
        const brewFirstEnv = { ...brewEnv };
        withEnvPath(brewFirstEnv, [ctx.brew.binDir, binA, binB, path.dirname(process.execPath), basePath()]);

        await pathEvidence(t, brewFirstEnv);
        await pathEvidence(t, npmFirstEnv);

        // PATH selects the npm copy: Homebrew must stay at the old version.
        const npmUpdate = await ocrExec(t, envA, ["update"], { env: npmFirstEnv, mode: "path" });
        t.assertEq(npmUpdate.code, 0, "PATH-selected npm update exit code");
        t.assertMatch(npmUpdate.stdout, `Successfully updated OpenCodeReview from v${oldV} to v${newV}.`, "npm copy upgraded");
        const npmAfter = await ocrVersion(t, envA, { env: npmFirstEnv, mode: "path" });
        t.assertEq(parseOcrVersion(npmAfter.stdout), newV, "npm copy version after update");
        await assertBrewVersion(t, ctx, brewEnv, oldV, "brew after PATH-selected npm update");
        const brewVersionCheck = await ocrVersion(t, brew, { env: brewEnv, mode: "explicit" });
        t.assertEq(parseOcrVersion(brewVersionCheck.stdout), oldV, "Homebrew copy still reports the old version");

        // PATH selects Homebrew: npm copies stay unchanged.
        const npmASha = sha256File(nativeBinaryFor(envA, ctx.platformPackage));
        const brewUpdate = await ocrExec(t, brew, ["update"], { env: brewFirstEnv, mode: "path" });
        t.assertEq(brewUpdate.code, 0, "PATH-selected Homebrew update exit code");
        t.assertMatch(
          brewUpdate.stdout,
          `Successfully updated OpenCodeReview from v${oldV} to v${newV}.`,
          "Homebrew copy upgraded"
        );
        await assertBrewVersion(t, ctx, brewEnv, newV, "brew after PATH-selected brew update");
        t.assertEq(
          sha256File(nativeBinaryFor(envA, ctx.platformPackage)),
          npmASha,
          "npm A binary unchanged by Homebrew update"
        );
        const aCheck = await ocrVersion(t, envA);
        t.assertEq(parseOcrVersion(aCheck.stdout), newV, "npm A version unchanged after Homebrew update");
        const bCheck = await ocrVersion(t, envB);
        t.assertEq(parseOcrVersion(bCheck.stdout), oldV, "npm B still old");

        // Absolute path: npm B updates alone while Homebrew is back at the old
        // version.
        await uninstallQuiet(ctx, brewEnv);
        await writeFormula(t, ctx, brewEnv, oldV);
        await installFromTap(t, ctx, brewEnv);
        await assertBrewVersion(t, ctx, brewEnv, oldV, "brew reset to old before absolute-path test");
        const bUpdate = await ocrExec(t, envB, ["update"], { env: envB.env, mode: "explicit" });
        t.assertEq(bUpdate.code, 0, "absolute-path npm B update exit code");
        t.assertMatch(bUpdate.stdout, `Successfully updated OpenCodeReview from v${oldV} to v${newV}.`, "npm B upgraded");
        const bAfter = await ocrVersion(t, envB);
        t.assertEq(parseOcrVersion(bAfter.stdout), newV, "npm B version after update");
        await assertBrewVersion(t, ctx, brewEnv, oldV, "brew after absolute npm B update");

        // Absolute path: Homebrew updates alone while npm B is already new.
        const bSha = sha256File(nativeBinaryFor(envB, ctx.platformPackage));
        // Build the Homebrew environment explicitly from brewBaseEnv rather
        // than spreading the npm environment, so npm-only variables cannot
        // leak into the "absolute Homebrew" scenario.
        const absBrewEnv = brewBaseEnv(ctx, { home: envB.home });
        withEnvPath(absBrewEnv, [binB, ctx.brew.binDir, path.dirname(process.execPath), basePath()]);
        const absBrewUpdate = await ocrExec(t, brew, ["update"], { env: absBrewEnv, mode: "explicit" });
        t.assertEq(absBrewUpdate.code, 0, "absolute-path Homebrew update exit code");
        t.assertMatch(
          absBrewUpdate.stdout,
          `Successfully updated OpenCodeReview from v${oldV} to v${newV}.`,
          "Homebrew upgraded via absolute path"
        );
        await assertBrewVersion(t, ctx, brewEnv, newV, "brew after absolute update");
        t.assertEq(
          sha256File(nativeBinaryFor(envB, ctx.platformPackage)),
          bSha,
          "npm B binary unchanged by absolute Homebrew update"
        );
        const bFinal = await ocrVersion(t, envB);
        t.assertEq(parseOcrVersion(bFinal.stdout), newV, "npm B version unchanged");
      },
    },
  ];
}
