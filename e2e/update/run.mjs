#!/usr/bin/env node

// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

// End-to-end verification for `ocr update` using real package managers:
// real npm against a local registry and real Homebrew against a temporary tap.
// Both an old and a new version are built from this repository and installed
// by the package manager, so detection, delegation, verification, and
// recovery run exactly as they do for a released CLI.

import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

import { LocalRegistry, REPO_ROOT, rmrf, run, runOnWindowsCmd } from "./lib.mjs";
import { buildArtifacts, findBrew } from "./env.mjs";
import { npmScenarios } from "./npm.mjs";
import { brewScenarios, initBrew, multiScenarios, teardownBrew } from "./brew.mjs";

export const SUITES = ["auto", "npm", "brew", "multi", "all"];

function optionValue(argv, index, flag) {
  const value = argv[index];
  if (value === undefined) throw new Error(`missing value for ${flag}`);
  return value;
}

export function parseArgs(argv) {
  const args = { suite: "auto", old: "1.15.0", new: "1.16.0", workDir: null, only: null };
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i];
    if (arg === "--suite") {
      args.suite = optionValue(argv, ++i, arg);
      if (!SUITES.includes(args.suite)) {
        throw new Error(`unknown suite: ${args.suite} (expected ${SUITES.join("|")})`);
      }
    } else if (arg === "--old") args.old = optionValue(argv, ++i, arg);
    else if (arg === "--new") args.new = optionValue(argv, ++i, arg);
    else if (arg === "--work-dir") args.workDir = optionValue(argv, ++i, arg);
    else if (arg === "--only") args.only = optionValue(argv, ++i, arg);
    else if (arg === "--help" || arg === "-h") {
      process.stdout.write(
        "Usage: node e2e/update/run.mjs [--suite auto|npm|brew|multi|all] [--old 1.15.0] [--new 1.16.0] [--work-dir DIR] [--only SUBSTRING]\n"
      );
      process.exit(0);
    } else {
      throw new Error(`unknown argument: ${arg}`);
    }
  }
  return args;
}

// Scenario code should throw Error instances, but a non-Error value still has
// to produce a useful FAIL line and a string error in summary.json.
export function errorMessage(error) {
  return error instanceof Error ? error.message : String(error);
}

function scenarioSuites(suite, brew) {
  const suites = [];
  if (suite === "auto" || suite === "all" || suite === "npm") suites.push("npm");
  if (suite === "all" || suite === "brew") suites.push("brew");
  if (suite === "all" || suite === "multi") suites.push("multi");
  if (suite === "auto" && brew) suites.push("brew", "multi");
  return suites;
}

export function selectScenarios(args, ctx, brew) {
  const suites = scenarioSuites(args.suite, brew);
  let scenarios = [];
  if (suites.includes("npm")) scenarios = scenarios.concat(npmScenarios(ctx));
  if (suites.includes("brew") || suites.includes("multi")) {
    if (!brew) {
      process.stdout.write("Homebrew is not available on this runner; skipping brew/multi suites.\n");
    } else {
      if (suites.includes("brew")) scenarios = scenarios.concat(brewScenarios(ctx));
      if (suites.includes("multi")) scenarios = scenarios.concat(multiScenarios(ctx));
    }
  }
  if (args.only) scenarios = scenarios.filter((spec) => spec.id.includes(args.only));
  return scenarios;
}

// A run that executes no scenario must never look green: a typo in --only or
// --suite, or a brew/multi selection on a host without Homebrew, otherwise
// writes "0 passed, 0 failed" and exits 0.
export function requireScenarios(args, scenarios) {
  if (scenarios.length === 0) {
    throw new Error(
      `no scenarios selected (suite=${args.suite}, only=${args.only || "none"}); ` +
        "check --suite/--only, and note brew/multi scenarios require Homebrew"
    );
  }
  return scenarios;
}

async function executeScenario(spec, ctx, results) {
  const dirs = ctx.dirs;
  const record = {
    id: spec.id,
    suite: spec.suite,
    title: spec.title,
    status: "PASS",
    assertions: 0,
    steps: [],
    error: null,
    startedAt: new Date().toISOString(),
  };
  const lines = [];
  const push = (line = "") => {
    lines.push(line);
    process.stdout.write(line + "\n");
  };
  const stepOf = (result) => {
    record.steps.push({
      display: result.display,
      exit: result.code,
      signal: result.signal,
      durationMs: result.durationMs,
    });
  };
  const printResult = (result) => {
    push(`$ ${result.display}`);
    if (result.stdout && result.stdout.trim()) push(result.stdout.trimEnd());
    if (result.stderr && result.stderr.trim()) push(result.stderr.trimEnd());
    push(`exit=${result.code === null || result.code === undefined ? result.signal || "null" : result.code}`);
    stepOf(result);
  };

  const t = {
    log: push,
    run: async (command, args, options = {}) => {
      const result = await run(command, args, options);
      printResult(result);
      return result;
    },
    win: async (command, args, options = {}) => {
      const result = await runOnWindowsCmd(command, args, options);
      printResult(result);
      return result;
    },
    assert(condition, message) {
      record.assertions += 1;
      if (!condition) throw new Error(`ASSERT: ${message}`);
    },
    assertEq(actual, expected, label) {
      record.assertions += 1;
      if (actual !== expected) {
        throw new Error(`ASSERT: ${label}: got ${JSON.stringify(actual)}, want ${JSON.stringify(expected)}`);
      }
    },
    assertMatch(text, needle, label) {
      record.assertions += 1;
      if (!String(text).includes(needle)) {
        throw new Error(`ASSERT: ${label}: output is missing ${JSON.stringify(needle)}\n--- output ---\n${String(text).slice(0, 2500)}`);
      }
    },
  };

  push(`=== ${spec.id} ===`);
  push(`# ${spec.title}`);
  const started = Date.now();
  try {
    await spec.run(t);
  } catch (error) {
    record.status = "FAIL";
    const message = errorMessage(error);
    record.error = message;
    push(`FAIL: ${message}`);
  } finally {
    // Injected registry behavior set by a failing scenario must not leak into
    // the scenarios that follow. Cleanup must never lose the scenario record:
    // a throwing reset is swallowed so the result is still written below.
    try {
      ctx.registry.resetBehavior();
    } catch (_) {}
  }
  record.durationMs = Date.now() - started;
  push(`${record.status}: ${spec.id} (${record.assertions} assertions, ${record.durationMs}ms)`);
  push();
  const filename = spec.id.replace(/[^A-Za-z0-9_.-]/g, "_");
  fs.writeFileSync(path.join(dirs.logs, `${filename}.log`), lines.join("\n") + "\n");
  if (spec.capture) {
    fs.writeFileSync(path.join(dirs.captures, `${filename}.txt`), lines.join("\n") + "\n");
  }
  results.push(record);
}

function writeSummary(dirs, ctx, results) {
  const summary = {
    generatedAt: new Date().toISOString(),
    os: process.platform,
    arch: process.arch,
    platformKey: ctx.artifacts.platformKey,
    node: process.version,
    oldVersion: ctx.oldVersion,
    newVersion: ctx.newVersion,
    repository: REPO_ROOT,
    scenarios: results.map((record) => ({
      id: record.id,
      suite: record.suite,
      title: record.title,
      status: record.status,
      assertions: record.assertions,
      durationMs: record.durationMs,
      error: record.error,
      steps: record.steps.length,
    })),
    passed: results.filter((record) => record.status === "PASS").length,
    failed: results.filter((record) => record.status === "FAIL").length,
  };
  fs.writeFileSync(path.join(dirs.results, "summary.json"), JSON.stringify(summary, null, 2) + "\n");
  const table = [
    "# ocr update E2E summary",
    "",
    `- Platform: ${process.platform}/${process.arch} (${process.version})`,
    `- Versions: old=${ctx.oldVersion}, new=${ctx.newVersion}`,
    `- Result: ${summary.passed} passed, ${summary.failed} failed`,
    "",
    "| Scenario | Status | Assertions |",
    "| --- | --- | --- |",
    ...results.map((record) => `| ${record.id} | ${record.status} | ${record.assertions} |`),
    "",
  ];
  fs.writeFileSync(path.join(dirs.results, "summary.md"), table.join("\n"));
  return summary;
}

const WORKDIR_MARKER = ".ocr-e2e-workdir";

// Removes a previous harness work directory only when it is empty or carries
// the marker this harness writes. A mistyped --work-dir must never delete an
// unrelated directory.
export function prepareWorkDir(workDir) {
  if (fs.existsSync(workDir)) {
    const entries = fs.readdirSync(workDir);
    if (entries.length > 0 && !entries.includes(WORKDIR_MARKER)) {
      throw new Error(
        `refusing to remove non-empty work directory ${workDir}: it was not created by this harness; ` +
          "use an empty --work-dir or remove it manually"
      );
    }
  }
  rmrf(workDir);
  const dirs = {
    work: workDir,
    results: path.join(workDir, "results"),
    logs: path.join(workDir, "results", "logs"),
    captures: path.join(workDir, "results", "captures"),
  };
  for (const dir of [workDir, dirs.results, dirs.logs, dirs.captures]) fs.mkdirSync(dir, { recursive: true });
  fs.writeFileSync(path.join(workDir, WORKDIR_MARKER), "ocr update E2E work directory; safe to remove\n");
  return dirs;
}

async function main() {
  const args = parseArgs(process.argv.slice(2));
  const workDir = path.resolve(args.workDir || process.env.E2E_WORK_DIR || path.join(os.tmpdir(), "ocr-e2e"));
  const dirs = prepareWorkDir(workDir);

  const ctx = {
    repoRoot: REPO_ROOT,
    workDir,
    dirs,
    oldVersion: args.old,
    newVersion: args.new,
    registry: null,
    artifacts: null,
  };
  const brew = Boolean(findBrew()) && initBrew(ctx);
  // Validate the selection before building artifacts so an empty run fails
  // fast instead of reporting a green run that executed nothing.
  const scenarios = requireScenarios(args, selectScenarios(args, ctx, brew));

  const registry = new LocalRegistry({
    tarballDir: path.join(workDir, "tgz"),
    brewDir: path.join(workDir, "brew"),
  });
  ctx.registry = registry;
  await registry.start();
  const results = [];
  let summary;
  try {
    process.stdout.write(`Building old=${args.old} and new=${args.new} artifacts for ${process.platform}/${process.arch}...\n`);
    ctx.artifacts = await buildArtifacts(ctx);
    ctx.platformPackage = ctx.artifacts.platformPackage;
    process.stdout.write(`Built binaries and packages under ${workDir}\n`);

    for (const spec of scenarios) {
      await executeScenario(spec, ctx, results);
    }
    summary = writeSummary(dirs, ctx, results);
    fs.writeFileSync(path.join(dirs.results, "registry-requests.log"), registry.log.join("\n") + "\n");
  } finally {
    // Release the local registry and undo any Homebrew installation the
    // brew/multi suites created, even when artifact building or a scenario
    // throws, instead of relying on the process exit path to tear it down.
    try {
      await teardownBrew(ctx);
    } catch (_) {
      // Best-effort cleanup must not mask the error that ended the run.
    } finally {
      await registry.stop();
    }
  }
  // A thrown error from the try block propagates past the finally and never
  // reaches this point; the guard protects against a summary that was never
  // produced without throwing, instead of a confusing TypeError on undefined.
  if (!summary) {
    throw new Error("E2E run finished without a summary; see earlier error output");
  }
  process.stdout.write(`\n${summary.passed} passed, ${summary.failed} failed. Results: ${dirs.results}\n`);
  if (summary.failed > 0) {
    process.stdout.write("Failed scenarios:\n");
    for (const record of results.filter((item) => item.status === "FAIL")) {
      process.stdout.write(`- ${record.id}: ${record.error}\n`);
    }
    process.exitCode = 1;
  }
}

const invokedDirectly =
  Boolean(process.argv[1]) && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url);

if (invokedDirectly) {
  main().catch((error) => {
    process.stderr.write(`E2E harness failed: ${error && (error.stack || error.message)}\n`);
    // Exit explicitly so a registry server or spawned child cannot keep the job
    // alive after a fatal harness error.
    process.exit(1);
  });
}
