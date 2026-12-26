// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

// npm suite: real npm installs from a local registry, covering basic
// upgrades, up-to-date runs, manual binaries, missing native binaries,
// multiple Node/npm environments, concurrency, and failure recovery.

import fs from "node:fs";
import path from "node:path";

import { PACKAGE_NAME, outputOf, sha256File, start, startOnWindowsCmd, waitFor, waitForExit } from "./lib.mjs";
import {
  MANUAL_URL,
  basePath,
  binDirFor,
  createNpmTarget,
  findOnPathFromEnv,
  installGlobal,
  nativeBinaryFor,
  ocrExec,
  ocrVersion,
  packageRootFor,
  parseOcrVersion,
  pathEvidence,
  platformPackageRootFor,
  readPackageJson,
  withEnvPath,
} from "./env.mjs";

// Both the launcher and the Go side resolve the state directory from
// OCR_HOME when it is set. Derive the lock path from the same environment that
// is passed to the child so the assertions watch the path the CLI actually
// uses instead of relying on the two formulas agreeing by coincidence.
function stateDirFor(target) {
  const env = target.env || {};
  const overrideKey = Object.keys(env).find((key) => key.toUpperCase() === "OCR_HOME");
  const override = overrideKey ? env[overrideKey] : null;
  return typeof override === "string" && override && path.isAbsolute(override)
    ? path.resolve(override)
    : path.join(target.home, ".opencodereview");
}

function lockPathFor(target) {
  return path.join(stateDirFor(target), "update.lock");
}

function startOcr(target, args, env) {
  if (process.platform === "win32") {
    return startOnWindowsCmd(target.ocrPath, args, { env });
  }
  return start(target.ocrPath, args, { env, detached: true });
}

// The lock is unlinked on release, so a read after waitFor(existsSync) can
// race with the first update finishing; tolerate a vanished lock instead of
// failing the scenario with ENOENT.
function readLockText(lockFile) {
  try {
    return fs.readFileSync(lockFile, "utf8").trim();
  } catch (_) {
    return null;
  }
}

function logFile(t, label, file) {
  if (!fs.existsSync(file)) {
    t.log(`${label}: (missing) ${file}`);
    return;
  }
  const size = fs.statSync(file).size;
  t.log(`${label}: ${file} (${size} bytes)`);
}

function packageVersionAt(t, dir, label) {
  const pkg = readPackageJson(dir);
  t.assert(pkg !== null, `${label}: package.json is readable`);
  if (pkg === null) return null;
  return pkg.version;
}

export function npmScenarios(ctx) {
  const scenarios = [];
  const oldV = ctx.oldVersion;
  const newV = ctx.newVersion;

  scenarios.push({
    id: "npm/basic-upgrade",
    suite: "npm",
    title: "Old global npm install upgrades to latest and verifies through the same entry point",
    capture: true,
    async run(t) {
      const target = createNpmTarget(ctx, "basic-upgrade", "prefix");
      await installGlobal(t, target, oldV);
      await pathEvidence(t, target.env);
      t.log(`Install prefix: ${target.root}`);
      t.log(`ocr command: ${target.ocrPath}`);
      logFile(t, "package.json", path.join(packageRootFor(target), "package.json"));
      logFile(t, "native binary", nativeBinaryFor(target, ctx.platformPackage));

      const before = await ocrVersion(t, target);
      t.assertEq(before.code, 0, "ocr version exit before update");
      t.assertEq(parseOcrVersion(before.stdout), oldV, "version before update");
      const pkgRoot = packageRootFor(target);
      t.assertEq(packageVersionAt(t, pkgRoot, "installed package before update"), oldV, "installed package version before update");
      const binBefore = nativeBinaryFor(target, ctx.platformPackage);
      t.assert(fs.existsSync(binBefore), "native binary exists after install");
      t.assertEq(
        sha256File(binBefore),
        ctx.artifacts.bin[oldV].sha256,
        "old native binary hash"
      );

      const update = await ocrExec(t, target, ["update"]);
      t.assertEq(update.code, 0, "ocr update exit code");
      t.assertMatch(update.stdout, `Current version: ${oldV}`, "update reports current version");
      t.assertMatch(update.stdout, "Install method: npm", "update reports npm method");
      t.assertMatch(
        update.stdout,
        `Successfully updated OpenCodeReview from v${oldV} to v${newV}.`,
        "update success message"
      );

      const after = await ocrVersion(t, target);
      t.assertEq(after.code, 0, "ocr version exit after update");
      t.assertEq(parseOcrVersion(after.stdout), newV, "version after update");
      t.assertEq(packageVersionAt(t, pkgRoot, "installed package after update"), newV, "installed package version after update");
      t.assertEq(
        packageVersionAt(t, platformPackageRootFor(target, ctx.platformPackage), "platform package after update"),
        newV,
        "platform package version after update"
      );
      const binAfter = nativeBinaryFor(target, ctx.platformPackage);
      t.assert(fs.existsSync(binAfter), "native binary exists after update");
      t.assertEq(
        sha256File(binAfter),
        ctx.artifacts.bin[newV].sha256,
        "new native binary hash"
      );
      const resolvedOcr = findOnPathFromEnv("ocr", target.env);
      t.assert(Boolean(resolvedOcr), "ocr still resolves on PATH after update");
      const sameEntry =
        process.platform === "win32"
          ? String(resolvedOcr).toLowerCase() === target.ocrPath.toLowerCase()
          : resolvedOcr === target.ocrPath;
      t.assert(sameEntry, "same npm bin entry point");
      await pathEvidence(t, target.env);
    },
  });

  scenarios.push({
    id: "npm/already-up-to-date",
    suite: "npm",
    title: "Running ocr update on the latest npm version reports up to date without reinstalling",
    async run(t) {
      const target = createNpmTarget(ctx, "already-latest", "prefix");
      await installGlobal(t, target, newV);
      const before = await ocrVersion(t, target);
      t.assertEq(parseOcrVersion(before.stdout), newV, "version before update");
      const downloadsBefore = ctx.registry.tarballHits.filter((name) => name.includes(newV)).length;
      const update = await ocrExec(t, target, ["update"]);
      t.assertEq(update.code, 0, "ocr update exit code");
      t.assertMatch(
        update.stdout,
        `OpenCodeReview is already up to date (v${newV}).`,
        "up-to-date message"
      );
      const downloadsAfter = ctx.registry.tarballHits.filter((name) => name.includes(newV)).length;
      t.assertEq(downloadsAfter, downloadsBefore, "no tarball was downloaded for an up-to-date run");
      const after = await ocrVersion(t, target);
      t.assertEq(parseOcrVersion(after.stdout), newV, "version after update");
    },
  });

  scenarios.push({
    id: "npm/no-update-env",
    suite: "npm",
    title: "OCR_NO_UPDATE=1 disables background checks but still allows explicit ocr update",
    async run(t) {
      const target = createNpmTarget(ctx, "no-update-env", "prefix");
      await installGlobal(t, target, oldV);
      const stateDir = stateDirFor(target);
      const version = await ocrVersion(t, target);
      t.assertEq(version.code, 0, "OCR_NO_UPDATE=1 ocr version exit");
      t.assertEq(parseOcrVersion(version.stdout), oldV, "version before update");
      t.assert(!fs.existsSync(path.join(stateDir, "last-update-check")), "no background check timestamp under OCR_NO_UPDATE=1");
      const update = await ocrExec(t, target, ["update"], { extraEnv: { OCR_NO_UPDATE: "1" } });
      t.assertEq(update.code, 0, "explicit update exit with OCR_NO_UPDATE=1");
      t.assertMatch(
        update.stdout,
        `Successfully updated OpenCodeReview from v${oldV} to v${newV}.`,
        "explicit update still upgrades with OCR_NO_UPDATE=1"
      );
      const after = await ocrVersion(t, target);
      t.assertEq(parseOcrVersion(after.stdout), newV, "version after explicit update");
    },
  });

  scenarios.push({
    id: "npm/missing-native-binary",
    suite: "npm",
    title: "Missing native binary is repaired for an old npm install and for the latest version",
    async run(t) {
      // Old package, binary file removed: upgrade restores the binary.
      const oldTarget = createNpmTarget(ctx, "missing-upgrade", "prefix");
      await installGlobal(t, oldTarget, oldV);
      const oldBin = nativeBinaryFor(oldTarget, ctx.platformPackage);
      fs.rmSync(oldBin, { force: true });
      const brokenOld = await ocrVersion(t, oldTarget);
      t.assertEq(brokenOld.code, 1, "ocr version fails with missing native binary");
      t.assertMatch(brokenOld.stderr, "OpenCodeReview binary not found", "missing binary error");
      const updateOld = await ocrExec(t, oldTarget, ["update"]);
      t.assertEq(updateOld.code, 0, "ocr update exit with missing binary on old package");
      t.assertMatch(updateOld.stdout, `Current version: ${oldV}`, "current version from package metadata");
      t.assertMatch(updateOld.stdout, `Successfully updated OpenCodeReview from v${oldV} to v${newV}.`, "upgrade repairs binary");
      t.assert(fs.existsSync(oldBin), "native binary restored by update");
      const afterOld = await ocrVersion(t, oldTarget);
      t.assertEq(parseOcrVersion(afterOld.stdout), newV, "version after repair");

      // Latest package, binary file removed: reinstall repairs it.
      const latestTarget = createNpmTarget(ctx, "missing-latest", "prefix");
      await installGlobal(t, latestTarget, newV);
      const latestBin = nativeBinaryFor(latestTarget, ctx.platformPackage);
      fs.rmSync(latestBin, { force: true });
      const brokenLatest = await ocrVersion(t, latestTarget);
      t.assertEq(brokenLatest.code, 1, "ocr version fails on latest with missing binary");
      const repair = await ocrExec(t, latestTarget, ["update"]);
      t.assertEq(repair.code, 0, "ocr update exit for latest package with missing binary");
      t.assertMatch(repair.stdout, `Current version: ${newV}`, "current version from package metadata");
      t.assertMatch(repair.stdout, "reinstalling to repair", "repair intent is reported");
      t.assertMatch(
        repair.stdout,
        `Successfully repaired OpenCodeReview v${newV}: reinstalled and verified through the same entry point.`,
        "repair success message"
      );
      t.assert(fs.existsSync(latestBin), "native binary restored by repair");
      const afterRepair = await ocrVersion(t, latestTarget);
      t.assertEq(afterRepair.code, 0, "ocr version works after repair");
      t.assertEq(parseOcrVersion(afterRepair.stdout), newV, "version after repair");

      // Latest package with the whole platform package removed: reinstall
      // restores the platform package.
      const pkgTarget = createNpmTarget(ctx, "missing-platform-pkg", "prefix");
      await installGlobal(t, pkgTarget, newV);
      const platformRoot = platformPackageRootFor(pkgTarget, ctx.platformPackage);
      fs.rmSync(platformRoot, { recursive: true, force: true });
      const brokenPkg = await ocrVersion(t, pkgTarget);
      t.assertEq(brokenPkg.code, 1, "ocr version fails without platform package");
      const repairPkg = await ocrExec(t, pkgTarget, ["update"]);
      t.assertEq(repairPkg.code, 0, "ocr update exit without platform package");
      t.assertMatch(repairPkg.stdout, "Successfully repaired OpenCodeReview", "platform package repair message");
      const afterPkg = await ocrVersion(t, pkgTarget);
      t.assertEq(afterPkg.code, 0, "ocr version works after platform package repair");
      t.assertEq(parseOcrVersion(afterPkg.stdout), newV, "version after platform package repair");
    },
  });

  scenarios.push({
    id: "npm/manual-binary-untouched",
    suite: "npm",
    title: "A manually installed binary is left untouched and receives manual update instructions",
    async run(t) {
      const target = createNpmTarget(ctx, "manual-npm-copy", "prefix");
      await installGlobal(t, target, oldV);
      const manualDir = path.join(ctx.workDir, "manual", "usr", "local", "bin");
      fs.mkdirSync(manualDir, { recursive: true });
      const manualName = process.platform === "win32" ? "ocr.exe" : "ocr";
      const manualPath = path.join(manualDir, manualName);
      fs.copyFileSync(ctx.artifacts.bin[oldV].path, manualPath);
      if (process.platform !== "win32") fs.chmodSync(manualPath, 0o755);
      const manual = { ...target, name: "manual", ocrPath: manualPath };
      const env = { ...target.env };
      withEnvPath(env, [manualDir, binDirFor(target), path.dirname(process.execPath), basePath()]);
      manual.env = env;
      const shaBefore = sha256File(manualPath);
      await pathEvidence(t, env);
      const version = await ocrVersion(t, manual);
      t.assertEq(version.code, 0, "manual binary reports a version");
      t.assertEq(parseOcrVersion(version.stdout), oldV, "manual binary version");
      const update = await ocrExec(t, manual, ["update"]);
      t.assertEq(update.code, 1, "manual binary update is refused");
      t.assertMatch(update.stdout, "Install method: unknown", "manual binary reports unknown install method");
      t.assertMatch(update.stderr, "only supports global npm and Homebrew installations", "manual binary explains supported channels");
      t.assertMatch(update.stderr, `Update it manually: ${MANUAL_URL}`, "manual binary gives manual instructions");
      t.assertEq(sha256File(manualPath), shaBefore, "manual binary is unchanged");
      const npmCopy = await ocrVersion(t, target);
      t.assertEq(parseOcrVersion(npmCopy.stdout), oldV, "npm copy is not updated by the manual binary");
    },
  });

  scenarios.push({
    id: "npm/multiple-node-envs",
    suite: "npm",
    title: "Two Node/npm environments: PATH selects one copy and absolute paths update the other",
    capture: true,
    async run(t) {
      const envA = createNpmTarget(ctx, "nvm-a", "nodeEnv");
      const envB = createNpmTarget(ctx, "nvm-b", "nodeEnv");
      await installGlobal(t, envA, oldV);
      await installGlobal(t, envB, oldV);
      const binA = binDirFor(envA);
      const binB = binDirFor(envB);
      const envPathA = { ...envA.env };
      withEnvPath(envPathA, [binA, binB, path.dirname(process.execPath), basePath()]);
      const envPathB = { ...envB.env };
      withEnvPath(envPathB, [binB, binA, path.dirname(process.execPath), basePath()]);

      t.log("A install path: " + envA.ocrPath);
      t.log("B install path: " + envB.ocrPath);
      await pathEvidence(t, envPathA);
      const aBefore = await ocrVersion(t, envA, { env: envPathA, mode: "path" });
      t.assertEq(aBefore.code, 0, "PATH-selected A version exit");
      t.assertEq(parseOcrVersion(aBefore.stdout), oldV, "PATH-selected A version");
      const bBefore = await ocrVersion(t, envB);
      t.assertEq(parseOcrVersion(bBefore.stdout), oldV, "B version before update");

      const updateA = await ocrExec(t, envA, ["update"], { env: envPathA, mode: "path" });
      t.assertEq(updateA.code, 0, "PATH-selected A update exit");
      t.assertMatch(updateA.stdout, `Successfully updated OpenCodeReview from v${oldV} to v${newV}.`, "A upgraded");
      const aAfter = await ocrVersion(t, envA, { env: envPathA, mode: "path" });
      t.assertEq(parseOcrVersion(aAfter.stdout), newV, "A version after update");
      const bAfterA = await ocrVersion(t, envB);
      t.assertEq(parseOcrVersion(bAfterA.stdout), oldV, "B stays unchanged after updating A");
      t.assertEq(packageVersionAt(t, packageRootFor(envB), "B package before update"), oldV, "B package version stays unchanged");
      t.assertEq(
        sha256File(nativeBinaryFor(envB, ctx.platformPackage)),
        ctx.artifacts.bin[oldV].sha256,
        "B native binary stays unchanged"
      );

      // Update B through its absolute path while its own Node environment is
      // selected on PATH. A must remain unchanged.
      const aSha = sha256File(nativeBinaryFor(envA, ctx.platformPackage));
      const updateB = await ocrExec(t, envB, ["update"], { env: envPathB, mode: "explicit" });
      t.assertEq(updateB.code, 0, "absolute-path B update exit");
      t.assertMatch(updateB.stdout, `Successfully updated OpenCodeReview from v${oldV} to v${newV}.`, "B upgraded");
      const bAfter = await ocrVersion(t, envB);
      t.assertEq(parseOcrVersion(bAfter.stdout), newV, "B version after update");
      const aAfterB = await ocrVersion(t, envA);
      t.assertEq(parseOcrVersion(aAfterB.stdout), newV, "A remains at updated version");
      t.assertEq(
        sha256File(nativeBinaryFor(envA, ctx.platformPackage)),
        aSha,
        "A native binary unchanged by B update"
      );
      await pathEvidence(t, envPathB);
    },
  });

  scenarios.push({
    id: "npm/concurrent-update",
    suite: "npm",
    title: "Two concurrent ocr update runs: only one performs the npm install",
    async run(t) {
      const target = createNpmTarget(ctx, "concurrent", "prefix");
      await installGlobal(t, target, oldV);
      const escaped = newV.replace(/\./g, "\\.");
      ctx.registry.setBehavior({
        delayMs: 3000,
        delayMatch: new RegExp(`open-code-review-${escaped}\\.tgz|ocr-.*-${escaped}\\.tgz`),
      });
      const lockFile = lockPathFor(target);
      const first = startOcr(target, ["update"], target.env);
      let second = null;
      try {
        const lockSeen = await waitFor(() => fs.existsSync(lockFile), 15000, 50);
        t.assert(Boolean(lockSeen), "first update acquired the lock before the second started");
        t.log(`lock while first runs: ${readLockText(lockFile) ?? "(released before read)"}`);
        second = startOcr(target, ["update"], target.env);
        const [r1, r2] = await Promise.all([
          waitForExit(first, 60000, "first concurrent update"),
          waitForExit(second, 60000, "second concurrent update"),
        ]);
        t.assert(!r1.timedOut && !r2.timedOut, "both concurrent updates exited within the timeout");
        for (const [label, result] of [["first", r1], ["second", r2]]) {
          t.log(`$ ocr update (${label}, pid ${result.child?.pid || "?"})`);
          if (result.stdout) t.log(String(result.stdout).trimEnd());
          if (result.stderr) t.log(String(result.stderr).trimEnd());
          t.log(`exit=${result.code}`);
        }
        t.assert(
          typeof r1.code === "number" && typeof r2.code === "number",
          `both concurrent updates report numeric exit codes (got ${r1.code}, ${r2.code})`
        );
        const codes = [r1.code, r2.code].sort((a, b) => a - b);
        t.assertEq(codes[0], 0, "one concurrent update exits 0");
        t.assertEq(codes[1], 1, "one concurrent update exits 1");
        const combined = [r1, r2].map((r) => outputOf(r)).join("\n");
        t.assertMatch(combined, `Successfully updated OpenCodeReview from v${oldV} to v${newV}.`, "one update upgrades");
        t.assertMatch(combined, "another update is already in progress", "the other update is rejected by the lock");
        const after = await ocrVersion(t, target);
        t.assertEq(parseOcrVersion(after.stdout), newV, "version after concurrent runs");
        t.assert(!fs.existsSync(lockFile), "update lock released after both runs");
      } finally {
        // Abort path: never leave a detached update running against the shared
        // registry when a wait or assertion throws.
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
    id: "npm/failed-update-retry",
    suite: "npm",
    title: "A failed npm install releases the lock and a later ocr update succeeds",
    async run(t) {
      const target = createNpmTarget(ctx, "failed-retry", "prefix");
      await installGlobal(t, target, oldV);
      const escaped = newV.replace(/\./g, "\\.");
      ctx.registry.setBehavior({
        failCount: 8,
        failMatch: new RegExp(`open-code-review-${escaped}\\.tgz|ocr-.*-${escaped}\\.tgz`),
      });
      const first = await ocrExec(t, target, ["update"]);
      ctx.registry.resetBehavior();
      t.assertEq(first.code, 1, "failed update exit code");
      t.assertMatch(first.stderr, "npm install -g " + PACKAGE_NAME + "@" + newV + " failed", "failure names npm install");
      t.assertMatch(first.stderr, `Update it manually: ${MANUAL_URL}`, "failure gives manual instructions");
      t.assert(!fs.existsSync(lockPathFor(target)), "lock released after failed update");
      const afterFail = await ocrVersion(t, target);
      t.assertEq(parseOcrVersion(afterFail.stdout), oldV, "version unchanged after failed update");
      const retry = await ocrExec(t, target, ["update"]);
      t.assertEq(retry.code, 0, "retry exit code");
      t.assertMatch(retry.stdout, `Successfully updated OpenCodeReview from v${oldV} to v${newV}.`, "retry succeeds");
      const after = await ocrVersion(t, target);
      t.assertEq(parseOcrVersion(after.stdout), newV, "version after retry");
    },
  });

  scenarios.push({
    id: "npm/interrupted-update-retry",
    suite: "npm",
    title: "An interrupted ocr update leaves a stale lock that the next run reclaims",
    async run(t) {
      const target = createNpmTarget(ctx, "interrupted", "prefix");
      await installGlobal(t, target, oldV);
      const escaped = newV.replace(/\./g, "\\.");
      ctx.registry.setBehavior({
        delayMs: 15000,
        delayMatch: new RegExp(`open-code-review-${escaped}\\.tgz|ocr-.*-${escaped}\\.tgz`),
      });
      const lockFile = lockPathFor(target);
      const running = startOcr(target, ["update"], target.env);
      try {
        const lockSeen = await waitFor(() => fs.existsSync(lockFile), 15000, 50);
        t.assert(Boolean(lockSeen), "interrupted update acquired the lock");
        t.log(`lock before interrupt: ${readLockText(lockFile) ?? "(released before read)"}`);
        const downloading = await waitFor(
          () => ctx.registry.tarballHits.some((name) => name.includes(newV)),
          15000,
          100
        );
        t.assert(Boolean(downloading), "interrupted update reached the download step");
        running.kill("SIGTERM");
        // A child whose npm/node grandchildren keep stdio open would otherwise
        // hang until the job timeout; bound the wait and fail with a clear
        // assertion when the process group does not exit.
        const interrupted = await waitForExit(running, 20000, "interrupted update");
        t.assert(
          !interrupted.timedOut && interrupted.signal !== "TIMEOUT",
          "interrupted update exited after SIGTERM"
        );
        t.log(`interrupted pid ${running.child?.pid || "?"} exited code=${interrupted.code} signal=${interrupted.signal}`);
        const staleLock = readLockText(lockFile);
        if (staleLock !== null) t.log(`stale lock after interrupt: ${staleLock}`);
        const afterInterrupt = await ocrVersion(t, target);
        t.assertEq(parseOcrVersion(afterInterrupt.stdout), oldV, "version unchanged after interrupted update");
      } finally {
        // Abort path: never leave the detached update running against the
        // shared registry with injected delay behavior when an assertion
        // throws before the interrupt.
        ctx.registry.resetBehavior();
        if (running.child && running.child.exitCode === null && running.child.signalCode === null) {
          running.kill("SIGKILL");
        }
      }
      const retry = await ocrExec(t, target, ["update"]);
      t.assertEq(retry.code, 0, "retry after interrupt exit code");
      t.assertMatch(retry.stdout, `Successfully updated OpenCodeReview from v${oldV} to v${newV}.`, "retry after interrupt succeeds");
      const after = await ocrVersion(t, target);
      t.assertEq(parseOcrVersion(after.stdout), newV, "version after retry");
      t.assert(!fs.existsSync(lockFile), "lock released after retry");
    },
  });

  return scenarios;
}
