#!/usr/bin/env node

// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

"use strict";

const fs = require("fs");
const path = require("path");
const os = require("os");
const https = require("https");
const { spawnSync } = require("child_process");

const { resolveNativeBinary } = require("./platform");
const { loadPackageJson } = require("./install");
const { isMainModule: isEntryPoint } = require("./runtime");
const { SEMVER_RE, parseVersionOutput, semverGt } = require("./version");

const DEFAULT_REGISTRY = "https://registry.npmjs.org";
const PACKAGE_NAME = "@alibaba-group/open-code-review";
const MANUAL_INSTRUCTIONS_URL = "https://open-codereview.ai/docs/installation";
// A lock older than every command timeout is treated as abandoned. The
// background check holds the lock for at most one npm install (120s), so a
// hung detached update cannot block an explicit `ocr update` forever.
const LOCK_STALE_MS = 10 * 60 * 1000;

// State shared with the launcher's background update check. The explicit
// `ocr update` command uses the same lock so the two never upgrade the same
// npm copy at once.
function updateStatePaths(home = os.homedir()) {
  const stateDir = path.join(home, ".opencodereview");
  return {
    stateDir,
    tsFile: path.join(stateDir, "last-update-check"),
    lockFile: path.join(stateDir, "update.lock"),
    hintFile: path.join(stateDir, "update-available"),
  };
}

function touchTimestamp(paths) {
  fs.mkdirSync(paths.stateDir, { recursive: true });
  const now = new Date();
  try {
    fs.utimesSync(paths.tsFile, now, now);
  } catch (_) {
    fs.writeFileSync(paths.tsFile, now.toISOString());
  }
}

function isProcessAlive(pid) {
  if (!Number.isInteger(pid) || pid <= 0) return false;
  try {
    process.kill(pid, 0);
    return true;
  } catch (e) {
    // EPERM means the process exists but belongs to another user.
    return Boolean(e && e.code === "EPERM");
  }
}

function readLockHolder(paths, now = Date.now()) {
  try {
    const pid = parseInt(fs.readFileSync(paths.lockFile, "utf8").trim(), 10);
    const stat = fs.statSync(paths.lockFile);
    return {
      pid: Number.isInteger(pid) && pid > 0 ? pid : null,
      ageMs: Math.max(0, now - stat.mtimeMs),
    };
  } catch (_) {
    return null;
  }
}

function lockHolderDetail(paths) {
  const holder = readLockHolder(paths);
  if (!holder || holder.pid === null) return "";
  return ` (held by pid ${holder.pid}, ${Math.round(holder.ageMs / 1000)}s)`;
}

// A lock is held while its recorded process is alive and the file is younger
// than every command timeout. Anything else is treated as abandoned.
function lockHolderActive(holder, now) {
  return (
    Boolean(holder) &&
    holder.pid !== null &&
    holder.ageMs < LOCK_STALE_MS &&
    isProcessAlive(holder.pid)
  );
}

function lockOwnedByCurrentProcess(paths) {
  try {
    return parseInt(fs.readFileSync(paths.lockFile, "utf8").trim(), 10) === process.pid;
  } catch (_) {
    return false;
  }
}

// Removes an abandoned lock by renaming it to a private path first. Renaming
// is atomic, so only one reclaimer can move a given lock file. What was moved
// is then inspected: a live lock that appeared between the stale check and the
// rename is put back instead of being deleted. Returns true when an abandoned
// lock was removed and the caller should retry acquiring the lock.
function discardAbandonedLock(paths, now) {
  const quarantine = `${paths.lockFile}.stale-${process.pid}-${Date.now()}`;
  try {
    fs.renameSync(paths.lockFile, quarantine);
  } catch (_) {
    // Another process reclaimed or released the lock first.
    return false;
  }
  let holder = null;
  try {
    const pid = parseInt(fs.readFileSync(quarantine, "utf8").trim(), 10);
    const stat = fs.statSync(quarantine);
    holder = {
      pid: Number.isInteger(pid) && pid > 0 ? pid : null,
      ageMs: Math.max(0, now - stat.mtimeMs),
    };
  } catch (_) {}
  if (lockHolderActive(holder, now)) {
    // The lock was replaced by a live holder after our check. Put it back
    // without overwriting a lock that another process created in the meantime:
    // link fails with EEXIST when paths.lockFile already exists.
    try {
      fs.linkSync(quarantine, paths.lockFile);
      fs.unlinkSync(quarantine);
    } catch (_) {
      try {
        fs.unlinkSync(quarantine);
      } catch (_) {}
    }
    return false;
  }
  try {
    fs.unlinkSync(quarantine);
  } catch (_) {}
  return true;
}

function acquireLock(paths, now = Date.now()) {
  fs.mkdirSync(paths.stateDir, { recursive: true });
  for (let attempt = 0; attempt < 5; attempt += 1) {
    try {
      fs.writeFileSync(paths.lockFile, String(process.pid), { flag: "wx" });
    } catch (e) {
      if (e.code !== "EEXIST") return false;
      if (lockHolderActive(readLockHolder(paths, now), now)) return false;
      // The recorded process is gone, or the lock outlived every command
      // timeout and is considered abandoned: move it out of the way and retry.
      discardAbandonedLock(paths, now);
      continue;
    }
    // A concurrent reclaimer can remove or replace the lock between the create
    // and this read. Only trust the lock when it still carries our pid.
    return lockOwnedByCurrentProcess(paths);
  }
  return false;
}

function releaseLock(paths) {
  // Only remove the lock this process still owns: a lock reclaimed as stale
  // while this process was suspended belongs to the new holder.
  if (!lockOwnedByCurrentProcess(paths)) return false;
  try {
    fs.unlinkSync(paths.lockFile);
    return true;
  } catch (_) {}
  return false;
}

function getInstalledVersion(binPath) {
  try {
    const result = spawnSync(binPath, ["version"], {
      encoding: "utf8",
      timeout: 3000,
      windowsHide: true,
    });
    return parseVersionOutput(result.stdout);
  } catch (_) {
    return null;
  }
}

function fetchLatestVersion(pkg) {
  const registry = (pkg.publishConfig && pkg.publishConfig.registry) || DEFAULT_REGISTRY;
  const pkgName = pkg.name;
  if (!pkgName) return Promise.resolve(null);
  const encodedName = pkgName.replace(/\//g, "%2F");
  const url = `${registry.replace(/\/$/, "")}/${encodedName}/latest`;
  if (!url.startsWith("https://")) return Promise.resolve(null);

  return new Promise((resolve) => {
    const options = {
      headers: { "User-Agent": "ocr-updater", Accept: "application/json" },
      timeout: 15000,
    };
    const req = https
      .get(url, options, (res) => {
        if (res.statusCode !== 200) {
          res.resume();
          resolve(null);
          return;
        }
        let data = "";
        res.on("data", (chunk) => (data += chunk));
        res.on("end", () => {
          try {
            const json = JSON.parse(data);
            resolve(json.version || null);
          } catch (_) {
            resolve(null);
          }
        });
        res.on("error", () => resolve(null));
      })
      .on("error", () => resolve(null));
    req.on("timeout", () => {
      req.destroy();
      resolve(null);
    });
  });
}

function writeHint(paths, latestVersion, pkgName) {
  try {
    fs.writeFileSync(paths.hintFile, JSON.stringify({ version: latestVersion, pkg: pkgName }));
  } catch (_) {}
}

function removeHint(paths) {
  try {
    fs.unlinkSync(paths.hintFile);
  } catch (_) {}
}

async function main() {
  const paths = updateStatePaths();
  touchTimestamp(paths);

  if (!acquireLock(paths)) return;

  try {
    const resolved = resolveNativeBinary();
    if (!resolved) return;

    const installedVersion = getInstalledVersion(resolved.path);
    if (!installedVersion) return;

    const pkg = loadPackageJson();
    const latestVersion = await fetchLatestVersion(pkg);
    if (!latestVersion) return;

    if (!SEMVER_RE.test(latestVersion)) return;

    if (!semverGt(latestVersion, installedVersion)) {
      removeHint(paths);
      return;
    }

    const pkgName = pkg.name;
    const result = runSync("npm", ["i", "-g", `${pkgName}@${latestVersion}`], {
      timeout: 120000,
    });

    if (commandFailed(result)) {
      writeHint(paths, latestVersion, pkgName);
    } else {
      removeHint(paths);
    }
  } catch (_) {
  } finally {
    releaseLock(paths);
  }
}

// Quotes one token for a cmd.exe command line. The update flow only passes
// npm subcommands, package names, and npm's own path; values containing spaces
// or shell metacharacters are wrapped in double quotes.
function quoteCmdToken(value) {
  const text = String(value);
  if (/^[A-Za-z0-9_@+=:,./\\-]+$/.test(text)) return text;
  if (text.includes('"')) {
    // cmd.exe has no reliable inline escape for a double quote, and the
    // update flow never passes values that contain one.
    throw new Error(`cannot quote a Windows command argument containing a double quote: ${text}`);
  }
  return `"${text}"`;
}

// Resolves npm's JS entry point next to a Windows npm.cmd shim so npm can run
// through node without a shell. Returns null for shims that are not a standard
// Node installation (for example a bare "npm" resolved from PATH).
function npmCliPath(command) {
  if (!path.isAbsolute(command) && !/[\\/]/.test(command)) return null;
  const candidate = path.join(path.dirname(command), "node_modules", "npm", "bin", "npm-cli.js");
  try {
    if (fs.statSync(candidate).isFile()) return candidate;
  } catch (_) {}
  return null;
}

// Returns the executable and arguments used to run one command. On Windows npm
// is a .cmd shim: it runs either through node's npm-cli.js without a shell or,
// when that entry point is unavailable, through cmd.exe /d /s /c with a fully
// quoted command line. Elsewhere (and for non-npm executables) the process is
// spawned directly.
function commandInvocation(command, args, options = {}) {
  const platform = options.platform || process.platform;
  const isNpmShim = command === "npm" || /\.(?:cmd|bat)$/i.test(command);
  if (platform !== "win32" || !isNpmShim) {
    return { command, args: [...args], windowsVerbatimArguments: false };
  }
  const npmCli = npmCliPath(command);
  if (npmCli) {
    return {
      command: options.node || process.execPath,
      args: [npmCli, ...args],
      windowsVerbatimArguments: false,
    };
  }
  const comspec = options.comspec || process.env.ComSpec || "cmd.exe";
  const line = [command, ...args].map(quoteCmdToken).join(" ");
  return {
    command: comspec,
    args: ["/d", "/s", "/c", `"${line}"`],
    windowsVerbatimArguments: true,
  };
}

function commandFailed(result) {
  return Boolean(result.error) || result.status !== 0 || Boolean(result.signal);
}

// Runs one command for the update flow.
function runSync(command, args, options = {}) {
  const invocation = commandInvocation(command, args, {
    platform: options.platform,
    node: options.node,
    comspec: options.comspec,
  });
  const result = spawnSync(invocation.command, invocation.args, {
    encoding: "utf8",
    timeout: options.timeout || 120000,
    shell: false,
    windowsHide: true,
    windowsVerbatimArguments: invocation.windowsVerbatimArguments,
    env: options.env || process.env,
  });
  return {
    status: result.status,
    signal: result.signal || null,
    stdout: result.stdout || "",
    stderr: result.stderr || "",
    error: result.error || null,
  };
}

function combineOutput(result) {
  return [result.stdout, result.stderr]
    .map((part) => String(part || "").trim())
    .filter(Boolean)
    .join("\n");
}

function failureOutput(result) {
  const output = combineOutput(result);
  if (output) return output;
  if (result.error) return result.error.message;
  if (result.signal) return `terminated by ${result.signal}`;
  return `exit status ${result.status}`;
}

function parseNpmViewVersion(output) {
  const text = String(output || "").trim();
  if (!text) return null;
  try {
    const parsed = JSON.parse(text);
    if (typeof parsed === "string") return parsed.trim();
  } catch (_) {}
  const match = text.match(/\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?/);
  return match ? match[0] : null;
}

function readPackageName(packageRoot) {
  try {
    const pkg = JSON.parse(fs.readFileSync(path.join(packageRoot, "package.json"), "utf8"));
    return pkg.name || PACKAGE_NAME;
  } catch (_) {
    return PACKAGE_NAME;
  }
}

function readPackageVersion(packageRoot) {
  try {
    const pkg = JSON.parse(fs.readFileSync(path.join(packageRoot, "package.json"), "utf8"));
    return typeof pkg.version === "string" ? pkg.version.trim() : null;
  } catch (_) {
    return null;
  }
}

// usablePackageVersion returns the installed npm package version when it can
// stand in for a failed `ocr version` probe. Development checkouts report
// 0.0.0 and are not treated as a release version.
function usablePackageVersion(packageRoot) {
  const version = readPackageVersion(packageRoot);
  if (!version || version === "0.0.0" || !SEMVER_RE.test(version)) return null;
  return version;
}

function resolvedPath(target) {
  let resolved = path.resolve(target);
  try {
    resolved = fs.realpathSync(resolved);
  } catch (_) {}
  return process.platform === "win32" ? resolved.toLowerCase() : resolved;
}

function samePath(a, b) {
  return resolvedPath(a) === resolvedPath(b);
}

// Candidate npm executables for a package under node_modules. Both the Unix
// layout (<prefix>/lib/node_modules, npm in <prefix>/bin) and the Windows
// layout (<prefix>/node_modules, npm.cmd beside it) are considered, but the
// candidate is only trusted after `npm root -g` reports this node_modules.
function candidateNpmBinaries(nodeModules) {
  const parent = path.dirname(nodeModules);
  const prefixes = [];
  if (path.basename(parent) === "lib") prefixes.push(path.dirname(parent));
  prefixes.push(parent);
  const candidates = [];
  const add = (candidate) => {
    if (candidates.includes(candidate)) return;
    try {
      if (fs.statSync(candidate).isFile()) candidates.push(candidate);
    } catch (_) {}
  };
  for (const prefix of prefixes) {
    add(path.join(prefix, "bin", "npm"));
    add(path.join(prefix, "npm.cmd"));
    add(path.join(prefix, "npm"));
  }
  return candidates;
}

function npmRootOf(npm, run) {
  const result = run(npm, ["root", "-g"], { timeout: 30000 });
  if (commandFailed(result)) return null;
  const lines = String(result.stdout || "").trim().split(/\r?\n/).filter(Boolean);
  return lines.length ? lines[lines.length - 1].trim() : null;
}

function nodeModulesRoot(packageRoot) {
  let dir = packageRoot;
  for (;;) {
    if (path.basename(dir) === "node_modules") return dir;
    const parent = path.dirname(dir);
    if (parent === dir) return null;
    dir = parent;
  }
}

function detectGlobalNpm(entry, run) {
  const packageRoot = path.dirname(path.dirname(entry));
  const nodeModules = nodeModulesRoot(packageRoot);
  if (!nodeModules) {
    return { method: "unsupported", reason: "not-npm-package" };
  }
  let queried = false;
  for (const npm of candidateNpmBinaries(nodeModules).concat("npm")) {
    const root = npmRootOf(npm, run);
    if (root === null) continue;
    queried = true;
    if (samePath(root, nodeModules)) {
      return { method: "npm", npm, nodeModules, packageRoot };
    }
  }
  return { method: "unsupported", reason: queried ? "not-global" : "npm-unavailable" };
}

function getEntryVersion(entry, node, run) {
  const result = run(node, [entry, "version"], {
    timeout: 30000,
    // Mark the probe so the launcher never re-enters the update flow when it
    // is invoked through a symlink or wrapper, and never runs a background check.
    env: Object.assign({}, process.env, { OCR_NO_UPDATE: "1", OCR_UPDATE_PHASE: "probe" }),
  });
  if (commandFailed(result)) {
    return { version: null, output: failureOutput(result) };
  }
  return { version: parseVersionOutput(result.stdout), output: failureOutput(result) };
}

function writeError(stderr, lines) {
  stderr.write(`Error: ${lines[0]}\n`);
  for (const line of lines.slice(1)) stderr.write(`${line}\n`);
}

function unsupportedReason(reason) {
  if (reason === "not-npm-package") return "This copy is not installed as an npm package.";
  if (reason === "npm-unavailable") return "The npm that owns this copy could not be run.";
  return "This copy is not inside the global npm prefix reported by npm.";
}

// runExplicitUpdate updates the global npm installation that owns `entry` and
// verifies the new version through the same entry point. It returns the
// process exit code: 0 for a verified upgrade, a verified repair, or a
// confirmed up-to-date copy; 1 otherwise. Only that npm copy is ever touched.
function runExplicitUpdate(options = {}) {
  const entry = options.entry || path.join(__dirname, "..", "bin", "ocr.js");
  const node = options.node || process.execPath;
  const run = options.run || runSync;
  const stdout = options.stdout || process.stdout;
  const stderr = options.stderr || process.stderr;
  const paths = updateStatePaths(options.home || os.homedir());
  const write = (line = "") => stdout.write(`${line}\n`);
  const fail = (lines) => {
    writeError(stderr, lines);
    return 1;
  };
  const packageRoot = path.dirname(path.dirname(entry));
  const pkgName = readPackageName(packageRoot);

  // Detect the owning installation before probing the entry point: unsupported
  // copies are never updated, and their version is read from package.json
  // rather than by spawning the launcher again.
  const install = detectGlobalNpm(entry, run);
  const packageVersion = usablePackageVersion(packageRoot);

  if (install.method !== "npm") {
    write(`Current version: ${packageVersion || "unknown"}`);
    write("Install method: unknown");
    write("");
    return fail([
      "ocr update from the npm launcher only supports global npm installations; nothing was changed.",
      unsupportedReason(install.reason),
      `Update it manually: ${MANUAL_INSTRUCTIONS_URL}`,
    ]);
  }

  let current = getEntryVersion(entry, node, run);
  const probeFailed = !current.version;
  if (!current.version && packageVersion) {
    // A missing native binary makes the launcher's `version` probe fail; the
    // installed package version still lets `ocr update` repair that copy.
    current = { version: packageVersion, output: current.output };
  }
  write(`Current version: ${current.version || "unknown"}`);
  write("Install method: npm");
  write("");

  if (!current.version || !SEMVER_RE.test(current.version)) {
    return fail([
      "could not determine the current version by running `ocr version`; nothing was changed.",
      current.output,
      `Update it manually: ${MANUAL_INSTRUCTIONS_URL}`,
    ].filter(Boolean));
  }

  const view = run(install.npm, ["view", `${pkgName}@latest`, "version", "--json"], {
    timeout: 60000,
  });
  const viewFailed = commandFailed(view);
  const latest = viewFailed ? null : parseNpmViewVersion(view.stdout);
  if (!latest || !SEMVER_RE.test(latest)) {
    const detail = viewFailed
      ? failureOutput(view)
      : `unexpected output from \`npm view ${pkgName}@latest version --json\`: ${combineOutput(view) || "(empty)"}`;
    return fail([
      "could not determine the latest version from npm; nothing was changed.",
      detail,
      `Update it manually: ${MANUAL_INSTRUCTIONS_URL}`,
    ].filter(Boolean));
  }

  // At the channel's latest version a failed probe still means the install is
  // broken (for example a missing native binary); reinstall it to repair.
  // Reinstalling an older latest would downgrade, so that case stays an
  // error instead of silently reporting the copy as up to date.
  const repair = probeFailed && latest === current.version;
  if (!semverGt(latest, current.version) && !repair) {
    if (probeFailed) {
      return fail([
        `could not verify the installed copy: \`ocr version\` failed while the package metadata reports v${current.version} and npm latest is v${latest}; nothing was changed.`,
        current.output,
        `Update it manually: ${MANUAL_INSTRUCTIONS_URL}`,
      ].filter(Boolean));
    }
    removeHint(paths);
    if (latest === current.version) {
      write(`OpenCodeReview is already up to date (v${current.version}).`);
    } else {
      write(`OpenCodeReview is already up to date (v${current.version}; npm latest is v${latest}).`);
    }
    return 0;
  }

  if (!acquireLock(paths)) {
    return fail([
      `another update is already in progress${lockHolderDetail(paths)}; wait for it to finish and run \`ocr update\` again.`,
    ]);
  }

  try {
    if (repair) {
      write(`OpenCodeReview v${current.version} is installed but its native binary could not be verified; reinstalling to repair.`);
    } else {
      write("Updating OpenCodeReview via npm...");
    }
    write("");
    const result = run(install.npm, ["install", "-g", `${pkgName}@latest`], { timeout: 120000 });
    if (commandFailed(result)) {
      return fail([
        repair
          ? `npm install -g ${pkgName}@latest failed, so the broken installation was not repaired.`
          : `npm install -g ${pkgName}@latest failed; the update could not be verified.`,
        failureOutput(result),
        `Update it manually: ${MANUAL_INSTRUCTIONS_URL}`,
      ].filter(Boolean));
    }

    const verified = getEntryVersion(entry, node, run);
    if (repair) {
      if (verified.version === current.version) {
        removeHint(paths);
        write(`Successfully repaired OpenCodeReview v${current.version}: reinstalled and verified through the same entry point.`);
        return 0;
      }
      return fail([
        `npm install -g ${pkgName}@latest finished, but \`ocr version\` reports ${verified.version ? `v${verified.version}` : "no parseable version"} instead of v${current.version}; the installation could not be repaired.`,
        verified.version ? "" : verified.output,
        "Run \`ocr version\` to check the installation.",
        `Update it manually: ${MANUAL_INSTRUCTIONS_URL}`,
      ].filter(Boolean));
    }
    if (verified.version && semverGt(verified.version, current.version)) {
      removeHint(paths);
      write(`Successfully updated OpenCodeReview from v${current.version} to v${verified.version}.`);
      return 0;
    }

    return fail([
      `npm install -g ${pkgName}@latest finished, but \`ocr version\` reports ${verified.version ? `v${verified.version}` : "no parseable version"} instead of v${latest}; the update could not be verified.`,
      verified.version ? "" : verified.output,
      "Run \`ocr version\` to check the installation.",
      `Update it manually: ${MANUAL_INSTRUCTIONS_URL}`,
    ].filter(Boolean));
  } finally {
    releaseLock(paths);
  }
}

// True when this file is the process entry point, including when it is loaded
// under a symlinked argv[1].
function isMainModule() {
  return isEntryPoint(module, __filename);
}

module.exports = {
  LOCK_STALE_MS,
  acquireLock,
  commandFailed,
  commandInvocation,
  detectGlobalNpm,
  getEntryVersion,
  isMainModule,
  parseNpmViewVersion,
  readLockHolder,
  releaseLock,
  runExplicitUpdate,
  updateStatePaths,
};

if (isMainModule()) {
  main().catch(() => {});
}
