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
const { updateStatePaths } = require("./update-state");
const { SEMVER_RE, parseVersionOutput, semverGt } = require("./version");

const DEFAULT_REGISTRY = "https://registry.npmjs.org";
const MANUAL_INSTRUCTIONS_URL = "https://open-codereview.ai/docs/installation";
// A lock older than every command timeout is treated as abandoned. The
// background check holds the lock for at most one npm install (120s), so a
// hung detached update cannot block an explicit `ocr update` forever.
const LOCK_STALE_MS = 10 * 60 * 1000;

function touchTimestamp(paths) {
  const now = new Date();
  try {
    fs.mkdirSync(paths.stateDir, { recursive: true });
    try {
      fs.utimesSync(paths.tsFile, now, now);
    } catch (_) {
      fs.writeFileSync(paths.tsFile, now.toISOString());
    }
  } catch (_) {
    // A read-only or full state directory only disables the cooldown
    // timestamp; it must not abort the background check.
  }
}

function debugLog(error) {
  if (!process.env.OCR_UPDATE_DEBUG) return;
  const detail = (error && (error.stack || error.message)) || String(error);
  process.stderr.write(`ocr background update failed: ${detail}\n`);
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

// Stat before reading: if the lock is released and reclaimed between the two
// calls, pairing the old mtime with the new holder's pid can only make a fresh
// lock look younger (not stale), so a live lock is never mistaken for an
// abandoned one.
function readLockHolderAt(file, now = Date.now()) {
  try {
    const stat = fs.statSync(file);
    const text = fs.readFileSync(file, "utf8").trim();
    // Use the same strict decimal check as lockOwnedByCurrentProcessAt, so a
    // corrupted lock like "123garbage" is not treated as pid 123.
    const pid = /^\d+$/.test(text) ? parseInt(text, 10) : NaN;
    return {
      pid: Number.isInteger(pid) && pid > 0 ? pid : null,
      ageMs: Math.max(0, now - stat.mtimeMs),
    };
  } catch (_) {
    return null;
  }
}

function readLockHolder(paths, now = Date.now()) {
  return readLockHolderAt(paths.lockFile, now);
}

function lockHolderDetail(paths) {
  const holder = readLockHolder(paths);
  if (!holder || holder.pid === null) return "";
  return ` (held by pid ${holder.pid}, ${Math.round(holder.ageMs / 1000)}s)`;
}

// A lock is held while its recorded process is alive and the file is younger
// than every command timeout. Anything else is treated as abandoned.
function lockHolderActive(holder) {
  return (
    Boolean(holder) &&
    holder.pid !== null &&
    holder.ageMs < LOCK_STALE_MS &&
    isProcessAlive(holder.pid)
  );
}

// Strict ownership check: only exact decimal digits equal to this process pid
// count, so a lock containing "<pid>garbage" is not treated as ours.
function lockOwnedByCurrentProcessAt(file) {
  try {
    const text = fs.readFileSync(file, "utf8").trim();
    return /^\d+$/.test(text) && text === String(process.pid);
  } catch (_) {
    return false;
  }
}

// One strict read is enough: immediate retries add no protection against a
// concurrent reclaimer (that race is not time-based) and only make a failed
// read look like it had a robustness guarantee it never provided.
function lockOwnedByCurrentProcess(paths) {
  return lockOwnedByCurrentProcessAt(paths.lockFile);
}

// Puts a lock that turned out to be live back where it was, without
// overwriting a lock another process created in the meantime: link fails with
// EEXIST when paths.lockFile already exists. Filesystems without hard links
// fall back to rename only when the target is still absent.
function restoreQuarantinedLock(paths, quarantine) {
  try {
    fs.linkSync(quarantine, paths.lockFile);
    fs.unlinkSync(quarantine);
  } catch (_) {
    try {
      if (fs.existsSync(paths.lockFile)) fs.unlinkSync(quarantine);
      else fs.renameSync(quarantine, paths.lockFile);
    } catch (_) {}
  }
}

// Removes an abandoned lock by renaming it to a private path first. Renaming
// is atomic, so only one reclaimer can move a given lock file. What was moved
// is then inspected: a live lock that appeared between the stale check and the
// rename is put back instead of being deleted. Returns "removed" when an
// abandoned lock was removed and the caller should retry acquiring the lock,
// "live" when the moved lock belongs to a live holder, and "contended" when
// another process reclaimed or released it first.
function discardAbandonedLock(paths, now) {
  const quarantine = `${paths.lockFile}.stale-${process.pid}-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
  try {
    fs.renameSync(paths.lockFile, quarantine);
  } catch (_) {
    // Another process reclaimed or released the lock first.
    return "contended";
  }
  const holder = readLockHolderAt(quarantine, now);
  if (lockHolderActive(holder)) {
    // The lock was replaced by a live holder after our check. Put it back
    // without overwriting a lock that another process created in the meantime.
    restoreQuarantinedLock(paths, quarantine);
    return "live";
  }
  try {
    fs.unlinkSync(quarantine);
    return "removed";
  } catch (_) {
    return "contended";
  }
}

function acquireLock(paths) {
  try {
    fs.mkdirSync(paths.stateDir, { recursive: true });
  } catch (error) {
    throw new Error(`cannot create update state directory ${paths.stateDir}: ${error.message}`);
  }
  for (let attempt = 0; attempt < 5; attempt += 1) {
    try {
      fs.writeFileSync(paths.lockFile, String(process.pid), { flag: "wx" });
    } catch (e) {
      if (e.code !== "EEXIST") {
        throw new Error(`cannot create update lock ${paths.lockFile}: ${e.message}`);
      }
      // Refresh the clock on every attempt so a lock that becomes stale while
      // we retry is judged against the current time.
      const now = Date.now();
      if (lockHolderActive(readLockHolder(paths, now))) return false;
      // The recorded process is gone, or the lock outlived every command
      // timeout and is considered abandoned: move it out of the way and retry.
      // Stop retrying when the moved lock turned out to have a live holder.
      if (discardAbandonedLock(paths, now) === "live") return false;
      continue;
    }
    // A concurrent reclaimer can remove or replace the lock between the create
    // and this read. Only trust the lock when it still carries our pid.
    if (lockOwnedByCurrentProcess(paths)) return true;
    // The ownership read failed or a reclaimer moved our lock. Release through
    // the same rename-and-verify path as releaseLock so a lock another process
    // created in the meantime is never unlinked.
    releaseLock(paths);
    return false;
  }
  return false;
}

function releaseLock(paths) {
  // Only remove the lock this process still owns: a lock reclaimed as stale
  // while this process was suspended belongs to the new holder.
  if (!lockOwnedByCurrentProcess(paths)) return false;
  // Move the lock aside atomically before verifying, so a concurrent reclaimer
  // that replaces it between the ownership check and the unlink cannot have
  // its new lock deleted by this process.
  const quarantine = `${paths.lockFile}.release-${process.pid}-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
  try {
    fs.renameSync(paths.lockFile, quarantine);
  } catch (_) {
    return false;
  }
  if (lockOwnedByCurrentProcessAt(quarantine)) {
    try {
      fs.unlinkSync(quarantine);
      return true;
    } catch (_) {
      return false;
    }
  }
  // Another process replaced the lock before it was moved: put it back.
  // link fails with EEXIST when paths.lockFile already exists, so a lock
  // created between the check and the restore is never overwritten.
  restoreQuarantinedLock(paths, quarantine);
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
  let acquired = false;
  try {
    acquired = acquireLock(paths);
  } catch (error) {
    debugLog(error);
    return;
  }
  if (!acquired) return;
  // Touch the timestamp only after the check actually runs: a background
  // attempt that loses the lock must not reset the cooldown.
  touchTimestamp(paths);

  try {
    const resolved = resolveNativeBinary();
    if (!resolved) return;

    const installedVersion = getInstalledVersion(resolved.path);
    if (!installedVersion) return;

    const pkg = loadPackageJson();
    // Never pass a malformed package name to npm; a corrupt package.json is
    // not an update channel.
    if (!isValidPackageName(pkg.name)) return;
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
  } catch (error) {
    debugLog(error);
  } finally {
    releaseLock(paths);
  }
}

// Quotes one token for a cmd.exe command line. The update flow only passes
// npm subcommands, package names, and npm's own path; values containing spaces
// or shell metacharacters are wrapped in double quotes. cmd.exe still expands
// %VAR% inside double quotes and has no reliable inline escape for % or a
// double quote, so those two are rejected loudly. The remaining metacharacters
// (& | ^ < >) are literal inside the quotes produced here.
function quoteCmdToken(value) {
  const text = String(value);
  if (/^[A-Za-z0-9_@+=:,./\\-]+$/.test(text)) return text;
  if (text.includes('"') || text.includes("%")) {
    throw new Error(`cannot quote a Windows command argument containing a double quote or percent sign: ${text}`);
  }
  return `"${text}"`;
}

// Resolves npm's JS entry point next to a Windows npm.cmd shim so npm can run
// through node without a shell. Returns null for shims that are not a standard
// Node installation (for example a bare "npm" resolved from PATH).
function npmCliPath(command) {
  // A relative command resolves against the launcher's cwd, which may differ
  // from where the shim was discovered; only absolute npm shims are trusted.
  if (!path.isAbsolute(command)) return null;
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
  const base = path.posix.basename(String(command).replace(/\\/g, "/")).toLowerCase();
  const isNpm = base === "npm" || base === "npm.cmd" || base === "npm.bat";
  const isCmdShim = isNpm || /\.(?:cmd|bat)$/i.test(command);
  if (platform !== "win32" || !isCmdShim) {
    return { command, args: [...args], windowsVerbatimArguments: false };
  }
  // Only npm's own shim is redirected to npm-cli.js; another .cmd/.bat is run
  // through cmd.exe so it invokes the intended command, not npm.
  const npmCli = isNpm ? npmCliPath(command) : null;
  if (npmCli) {
    return {
      command: options.node || process.execPath,
      args: [npmCli, ...args],
      windowsVerbatimArguments: false,
    };
  }
  // Never rely on PATH resolution or an inherited ComSpec: either could point
  // at an arbitrary executable. Derive cmd.exe from the Windows directory
  // instead; tests may pass options.comspec explicitly.
  const systemRoot = process.env.SystemRoot || process.env.windir || "C:\\Windows";
  const comspec = options.comspec || path.win32.join(systemRoot, "System32", "cmd.exe");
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
  let invocation;
  try {
    invocation = commandInvocation(command, args, {
      platform: options.platform,
      node: options.node,
      comspec: options.comspec,
    });
  } catch (error) {
    // A command line that cannot be quoted for cmd.exe fails the command with
    // its detail instead of throwing past the "nothing was changed" reporting.
    return { status: null, signal: null, stdout: "", stderr: "", error };
  }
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

// npm prints notice/warn/error diagnostics around the `--json` payload. Drop
// those lines before matching a version, so a version-like number in a
// diagnostic (for example an npm update notice) cannot be picked instead of
// the package's latest version.
const NPM_DIAGNOSTIC_LINE_RE = /^npm\s+(?:(?:notice|warn|error|info|timing|verb|sill|http)\b|ERR!)/i;

function parseNpmViewVersion(output) {
  const text = String(output || "").trim();
  if (!text) return null;
  const payloadLines = text
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line && !NPM_DIAGNOSTIC_LINE_RE.test(line));
  if (payloadLines.length === 0) return null;
  for (const candidate of [text, ...payloadLines]) {
    try {
      const parsed = JSON.parse(candidate);
      if (typeof parsed === "string") return parsed.trim();
    } catch (_) {}
  }
  // The fallback result can become an install spec, so only accept a payload
  // that is exactly one version rather than a version-like substring of an
  // unexpected diagnostic.
  const payload = payloadLines.join("\n");
  const match = payload.match(/^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$/);
  return match ? match[0] : null;
}

// Returns the installed package name, or null when package.json is missing,
// corrupt, or has no name. A corrupt package.json is not an update channel:
// falling back to a hardcoded name could install a different package over it.
function readPackageName(packageRoot) {
  try {
    const pkg = JSON.parse(fs.readFileSync(path.join(packageRoot, "package.json"), "utf8"));
    return typeof pkg.name === "string" && pkg.name !== "" ? pkg.name : null;
  } catch (_) {
    return null;
  }
}

// npm package names are lowercase and limited to URL-safe characters. Reject
// anything else before it reaches a command line (cmd.exe quoting is fragile
// for metacharacters), failing fast with the manual-update instructions.
const NPM_PACKAGE_NAME_RE = /^(?:@[a-z0-9-~][a-z0-9-._~]*\/)?[a-z0-9-~][a-z0-9-._~]*$/;

function isValidPackageName(name) {
  return typeof name === "string" && name.length > 0 && name.length <= 214 && NPM_PACKAGE_NAME_RE.test(name);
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
  const output = combineOutput(result);
  if (commandFailed(result)) {
    return { version: null, output: output || failureOutput(result) };
  }
  // On success the captured banner is not a failure diagnostic; keep it out of
  // failureOutput() so later error paths do not confuse the two.
  return { version: parseVersionOutput(result.stdout), output };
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
  const paths = updateStatePaths(options.home ?? os.homedir(), options.env ?? process.env);
  const write = (line = "") => stdout.write(`${line}\n`);
  const fail = (lines) => {
    writeError(stderr, lines);
    return 1;
  };
  const packageRoot = path.dirname(path.dirname(entry));
  const pkgName = readPackageName(packageRoot);
  if (!pkgName) {
    return fail([
      "could not read the installed package name from package.json; nothing was changed.",
      `Update it manually: ${MANUAL_INSTRUCTIONS_URL}`,
    ]);
  }
  if (!isValidPackageName(pkgName)) {
    return fail([
      `the installed package name ${JSON.stringify(pkgName)} is not a valid npm package name; nothing was changed.`,
      `Update it manually: ${MANUAL_INSTRUCTIONS_URL}`,
    ]);
  }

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

  let acquired = false;
  try {
    acquired = acquireLock(paths);
  } catch (error) {
    return fail([
      `could not acquire the update lock: ${error.message}`,
      `Update it manually: ${MANUAL_INSTRUCTIONS_URL}`,
    ].filter(Boolean));
  }
  if (!acquired) {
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
    // Pin the install to the exact version that was resolved and compared,
    // so a newer publish between the view and install calls cannot change what
    // gets installed or verified.
    const installSpec = `${pkgName}@${latest}`;
    const result = run(install.npm, ["install", "-g", installSpec], { timeout: 120000 });
    if (commandFailed(result)) {
      return fail([
        repair
          ? `npm install -g ${installSpec} failed, so the broken installation was not repaired.`
          : `npm install -g ${installSpec} failed; the update could not be verified.`,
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
        `npm install -g ${installSpec} finished, but \`ocr version\` reports ${verified.version ? `v${verified.version}` : "no parseable version"} instead of v${current.version}; the installation could not be repaired.`,
        verified.version ? "" : verified.output,
        "Run \`ocr version\` to check the installation.",
        `Update it manually: ${MANUAL_INSTRUCTIONS_URL}`,
      ].filter(Boolean));
    }
    // The install was pinned to the resolved latest version, so verification
    // must match it rather than merely being newer than the previous version.
    if (verified.version === latest) {
      removeHint(paths);
      write(`Successfully updated OpenCodeReview from v${current.version} to v${verified.version}.`);
      return 0;
    }

    return fail([
      `npm install -g ${installSpec} finished, but \`ocr version\` reports ${verified.version ? `v${verified.version}` : "no parseable version"} instead of v${latest}; the update could not be verified.`,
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
  isValidPackageName,
  isMainModule,
  parseNpmViewVersion,
  readLockHolder,
  releaseLock,
  runExplicitUpdate,
  updateStatePaths,
};

if (isMainModule()) {
  main().catch((error) => debugLog(error));
}
