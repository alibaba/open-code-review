#!/usr/bin/env node

// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

"use strict";

const fs = require("fs");
const path = require("path");
const os = require("os");
const https = require("https");
const { spawnSync } = require("child_process");

const { IS_WINDOWS, resolveNativeBinary } = require("./platform");
const { loadPackageJson } = require("./install");
const { SEMVER_RE, parseVersionOutput, semverGt } = require("./version");

const DEFAULT_REGISTRY = "https://registry.npmjs.org";
const PACKAGE_NAME = "@alibaba-group/open-code-review";
const MANUAL_INSTRUCTIONS_URL = "https://open-codereview.ai/docs/installation";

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

function acquireLock(paths) {
  fs.mkdirSync(paths.stateDir, { recursive: true });
  try {
    fs.writeFileSync(paths.lockFile, String(process.pid), { flag: "wx" });
    return true;
  } catch (e) {
    if (e.code !== "EEXIST") return false;
    try {
      const pid = parseInt(fs.readFileSync(paths.lockFile, "utf8").trim(), 10);
      process.kill(pid, 0);
      return false;
    } catch (_) {
      try {
        fs.unlinkSync(paths.lockFile);
        fs.writeFileSync(paths.lockFile, String(process.pid), { flag: "wx" });
        return true;
      } catch (_2) {
        return false;
      }
    }
  }
}

function releaseLock(paths) {
  try {
    fs.unlinkSync(paths.lockFile);
  } catch (_) {}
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
    const result = spawnSync("npm", ["i", "-g", `${pkgName}@${latestVersion}`], {
      encoding: "utf8",
      timeout: 120000,
      shell: IS_WINDOWS,
      windowsHide: true,
    });

    if (result.status === 0) {
      removeHint(paths);
    } else {
      writeHint(paths, latestVersion, pkgName);
    }
  } catch (_) {
  } finally {
    releaseLock(paths);
  }
}

// Runs one command for the explicit update flow. On Windows, npm is a .cmd
// shim and must go through cmd.exe; a quoted command path keeps prefixes such
// as C:\Program Files\nodejs working.
function runSync(command, args, options = {}) {
  const useShell = IS_WINDOWS && (command === "npm" || /\.(?:cmd|bat)$/i.test(command));
  const file = useShell && /\s/.test(command) ? `"${command}"` : command;
  const result = spawnSync(file, args, {
    encoding: "utf8",
    timeout: options.timeout || 120000,
    shell: useShell,
    windowsHide: true,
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
  if (result.error || result.status !== 0) return null;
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
    env: Object.assign({}, process.env, { OCR_NO_UPDATE: "1" }),
  });
  if (result.error || result.status !== 0) {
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
// process exit code: 0 for a verified upgrade or a confirmed up-to-date copy,
// 1 otherwise. Only that npm copy is ever touched.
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

  const current = getEntryVersion(entry, node, run);
  const install = detectGlobalNpm(entry, run);

  if (install.method !== "npm") {
    write(`Current version: ${current.version || "unknown"}`);
    write("Install method: unknown");
    write("");
    return fail([
      "ocr update only supports global npm and Homebrew installations; nothing was changed.",
      unsupportedReason(install.reason),
      `Update it manually: ${MANUAL_INSTRUCTIONS_URL}`,
    ]);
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
  const latest = view.error || view.status !== 0 ? null : parseNpmViewVersion(view.stdout);
  if (!latest || !SEMVER_RE.test(latest)) {
    return fail([
      "could not determine the latest version from npm; nothing was changed.",
      view.error || view.status !== 0 ? failureOutput(view) : "",
      `Update it manually: ${MANUAL_INSTRUCTIONS_URL}`,
    ].filter(Boolean));
  }

  if (!semverGt(latest, current.version)) {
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
      "another update is already in progress; wait for it to finish and run `ocr update` again.",
    ]);
  }

  try {
    write("Updating OpenCodeReview via npm...");
    write("");
    const result = run(install.npm, ["install", "-g", `${pkgName}@latest`], { timeout: 120000 });
    if (result.error || result.status !== 0) {
      return fail([
        `npm install -g ${pkgName}@latest failed; the update could not be verified.`,
        failureOutput(result),
        `Update it manually: ${MANUAL_INSTRUCTIONS_URL}`,
      ].filter(Boolean));
    }

    const verified = getEntryVersion(entry, node, run);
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

module.exports = {
  detectGlobalNpm,
  parseNpmViewVersion,
  runExplicitUpdate,
  updateStatePaths,
};

if (require.main === module) {
  main().catch(() => {});
}