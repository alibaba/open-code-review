// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

// Artifact building and isolated npm/Homebrew environment helpers for the
// update E2E harness.

import crypto from "node:crypto";
import fs from "node:fs";
import path from "node:path";

import { PACKAGE_NAME, findOnPath, outputOf, platformKey, run, runOnWindowsCmd, sha256File } from "./lib.mjs";

export const MANUAL_URL = "https://open-codereview.ai/docs/installation";

export function parseOcrVersion(text) {
  // Match the Go parser: version starts a line, includes build metadata, and is
  // not accepted as a prefix of a longer token.
  const match = String(text || "").match(/^open-code-review\s+v?(\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?)(?=\s|$)/m);
  return match ? match[1] : null;
}

// Homebrew is only available on macOS; both supported prefixes are checked
// without relying on the caller's PATH.
export function findBrew() {
  if (process.platform !== "darwin") return null;
  for (const candidate of ["/opt/homebrew/bin/brew", "/usr/local/bin/brew"]) {
    if (fs.existsSync(candidate)) return candidate;
  }
  return null;
}

export function basePath() {
  return process.env.PATH || process.env.Path || "";
}

// Windows environment names are case-insensitive, but a plain object copied
// from process.env can keep a key that differs from the override only by case.
// Delete such variants so the sandbox override is the value the child sees.
export function setEnvValue(env, name, value) {
  if (process.platform === "win32") {
    const lower = name.toLowerCase();
    for (const key of Object.keys(env)) {
      if (key !== name && key.toLowerCase() === lower) delete env[key];
    }
  }
  env[name] = value;
}

export function deleteEnvValue(env, name) {
  if (process.platform === "win32") {
    const lower = name.toLowerCase();
    for (const key of Object.keys(env)) {
      if (key.toLowerCase() === lower) delete env[key];
    }
    return;
  }
  delete env[name];
}

export function withEnvPath(env, parts) {
  const value = parts.filter(Boolean).join(path.delimiter);
  if (process.platform === "win32") {
    setEnvValue(env, "PATH", value);
    return env;
  }
  env.PATH = value;
  env.Path = value;
  return env;
}

// sandboxEnv builds the isolated environment shared by the npm and Homebrew
// suites: sandbox home/state directory, cleared update flags, and a PATH that
// resolves the sandboxed node first. Windows case variants are handled here so
// callers never assign HOME/USERPROFILE/OCR_HOME directly.
export function sandboxEnv({ home, pathExtra = [] }) {
  const env = { ...process.env };
  deleteEnvValue(env, "OCR_NO_UPDATE");
  deleteEnvValue(env, "OCR_UPDATE_INTERVAL");
  withEnvPath(env, [...pathExtra, path.dirname(process.execPath), basePath()]);
  setEnvValue(env, "HOME", home);
  setEnvValue(env, "USERPROFILE", home);
  setEnvValue(env, "OCR_HOME", path.join(home, ".opencodereview"));
  return env;
}

export function npmBaseEnv(ctx, { name, home, prefix, pathExtra }) {
  const env = sandboxEnv({ home, pathExtra });
  setEnvValue(env, "npm_config_registry", ctx.registry.url);
  setEnvValue(env, "npm_config_cache", path.join(ctx.workDir, "caches", name));
  setEnvValue(env, "npm_config_audit", "false");
  setEnvValue(env, "npm_config_fund", "false");
  setEnvValue(env, "npm_config_update_notifier", "false");
  setEnvValue(env, "npm_config_progress", "false");
  setEnvValue(env, "npm_config_fetch_retries", "0");
  setEnvValue(env, "npm_config_loglevel", "warn");
  if (prefix) setEnvValue(env, "npm_config_prefix", prefix);
  else deleteEnvValue(env, "npm_config_prefix");
  return env;
}

// createNodeEnv builds an isolated Node installation that behaves like an NVM
// version directory: its own node binary, npm and global node_modules. Each
// copy's npm reports its own prefix, so multiple npm environments can coexist
// without sharing npm_config_prefix.
function createNodeEnv(ctx, name) {
  const root = path.join(ctx.workDir, "nodes", name);
  const home = path.join(ctx.workDir, "homes", name);
  const binDir = path.join(root, "bin");
  fs.mkdirSync(binDir, { recursive: true });
  fs.mkdirSync(home, { recursive: true });
  const nodeDir = path.dirname(process.execPath);
  if (process.platform === "win32") {
    linkOrCopy(process.execPath, path.join(root, "node.exe"));
    for (const shim of ["npm.cmd", "npx.cmd"]) {
      const source = path.join(nodeDir, shim);
      if (fs.existsSync(source)) fs.copyFileSync(source, path.join(root, shim));
    }
    const realNpm = path.join(nodeDir, "node_modules", "npm");
    const npmDest = path.join(root, "node_modules", "npm");
    fs.mkdirSync(path.dirname(npmDest), { recursive: true });
    try {
      fs.symlinkSync(realNpm, npmDest, "junction");
    } catch (error) {
      if (!fs.existsSync(npmDest)) throw error;
    }
    const env = npmBaseEnv(ctx, { name, home, prefix: null, pathExtra: [root] });
    return { name, kind: "nodeEnv", root, home, env, ocrPath: path.join(root, "ocr.cmd") };
  }
  const realPrefix = path.dirname(nodeDir);
  const realNpm = path.join(realPrefix, "lib", "node_modules", "npm");
  if (!fs.existsSync(realNpm)) throw new Error(`cannot find npm installation at ${realNpm}`);
  const nodeDest = path.join(binDir, "node");
  linkOrCopy(process.execPath, nodeDest);
  fs.chmodSync(nodeDest, 0o755);
  const npmDest = path.join(root, "lib", "node_modules", "npm");
  fs.mkdirSync(path.dirname(npmDest), { recursive: true });
  try {
    fs.symlinkSync(realNpm, npmDest, "dir");
  } catch (error) {
    if (!fs.existsSync(npmDest)) throw error;
  }
  const npmLink = path.join(binDir, "npm");
  try {
    fs.symlinkSync("../lib/node_modules/npm/bin/npm-cli.js", npmLink);
  } catch (error) {
    if (!fs.existsSync(npmLink)) throw error;
  }
  const env = npmBaseEnv(ctx, { name, home, prefix: null, pathExtra: [binDir] });
  return { name, kind: "nodeEnv", root, home, env, ocrPath: path.join(binDir, "ocr") };
}

function linkOrCopy(source, destination) {
  try {
    fs.linkSync(source, destination);
  } catch (_) {
    fs.copyFileSync(source, destination);
  }
}

export function createNpmTarget(ctx, name, kind = "prefix") {
  if (kind === "nodeEnv") return createNodeEnv(ctx, name);
  const root = path.join(ctx.workDir, "prefixes", name);
  const home = path.join(ctx.workDir, "homes", name);
  const binDir = path.join(root, "bin");
  fs.mkdirSync(binDir, { recursive: true });
  fs.mkdirSync(home, { recursive: true });
  const pathExtra = process.platform === "win32" ? [root] : [binDir];
  const env = npmBaseEnv(ctx, { name, home, prefix: root, pathExtra });
  const ocrPath = process.platform === "win32" ? path.join(root, "ocr.cmd") : path.join(binDir, "ocr");
  return { name, kind: "prefix", root, home, env, ocrPath };
}

export function binDirFor(target) {
  if (process.platform === "win32") return target.root;
  return path.join(target.root, "bin");
}

function globalNodeModulesFor(target) {
  return process.platform === "win32"
    ? path.join(target.root, "node_modules")
    : path.join(target.root, "lib", "node_modules");
}

export function packageRootFor(target) {
  return path.join(globalNodeModulesFor(target), ...PACKAGE_NAME.split("/"));
}

export function platformPackageRootFor(target, platformPackage) {
  const base = globalNodeModulesFor(target);
  const [scope, leaf] = platformPackage.split("/");
  const nested = path.join(packageRootFor(target), "node_modules", scope, leaf);
  const sibling = path.join(base, scope, leaf);
  for (const candidate of [nested, sibling]) {
    if (fs.existsSync(candidate)) return candidate;
  }
  return nested;
}

export function nativeBinaryFor(target, platformPackage) {
  const filename = process.platform === "win32" ? "opencodereview.exe" : "opencodereview";
  // Both candidates derive from the shared helpers instead of re-deriving one
  // of them here, so the nested/sibling layout knowledge lives in one place.
  const nested = path.join(packageRootFor(target), "node_modules", ...platformPackage.split("/"), "bin", filename);
  const outer = path.join(platformPackageRootFor(target, platformPackage), "bin", filename);
  for (const candidate of [nested, outer]) {
    if (fs.existsSync(candidate)) return candidate;
  }
  return nested;
}

export function readPackageJson(dir) {
  try {
    return JSON.parse(fs.readFileSync(path.join(dir, "package.json"), "utf8"));
  } catch (_) {
    return null;
  }
}

export function findOnPathFromEnv(name, env) {
  // Windows environment names are case-insensitive; Node may preserve an
  // inherited casing such as "PathExt".
  const pathExtKey = Object.keys(env).find((key) => key.toUpperCase() === "PATHEXT");
  return findOnPath(name, env.PATH || env.Path || "", pathExtKey ? env[pathExtKey] : "");
}

// execCmd runs one command, going through cmd.exe on Windows so npm and ocr
// .cmd shims behave as they do for a Windows user.
export async function execCmd(t, command, args, env, options = {}) {
  if (process.platform === "win32") return t.win(command, args, { env, ...options });
  return t.run(command, args, { env, ...options });
}

export async function installGlobal(t, target, version) {
  const npm = findOnPathFromEnv("npm", target.env);
  t.assert(Boolean(npm), "npm resolves on the target environment PATH");
  const result = await execCmd(t, npm, ["install", "-g", `${PACKAGE_NAME}@${version}`], target.env, { timeout: 180000 });
  t.assertEq(result.code, 0, `npm install -g ${PACKAGE_NAME}@${version} exit code`);
  return result;
}

export async function ocrExec(t, target, args, options = {}) {
  const env = { ...(options.env || target.env), ...(options.extraEnv || {}) };
  const mode = options.mode || "target";
  let command;
  if (mode === "path") {
    command = findOnPathFromEnv("ocr", env);
    t.assert(Boolean(command), "ocr resolves on the configured PATH");
  } else if (mode === "explicit") {
    command = options.command || target.ocrPath;
  } else {
    command = target.ocrPath;
  }
  return execCmd(t, command, args, env, { timeout: options.timeout || 180000 });
}

export async function ocrVersion(t, target, options = {}) {
  const extraEnv = { OCR_NO_UPDATE: "1", ...(options.extraEnv || {}) };
  return ocrExec(t, target, ["version"], { ...options, extraEnv });
}

export async function pathEvidence(t, env) {
  if (process.platform === "win32") {
    // Use the case-insensitive helper so an inherited Path variant cannot win
    // over the PATH under test on Windows.
    const envWithPath = withEnvPath({ ...env }, [env.PATH || env.Path || ""]);
    const r = await t.win("where", ["ocr"], { env: envWithPath, display: "where ocr" });
    return r;
  }
  const r = await t.run("bash", ["-c", "type -a ocr"], { env, display: "type -a ocr" });
  return r;
}

export async function buildArtifacts(ctx) {
  const { repoRoot, workDir, oldVersion, newVersion, registry } = ctx;
  const pk = platformKey();
  const exe = process.platform === "win32" ? ".exe" : "";
  const binDir = path.join(workDir, "bin");
  const packDir = path.join(workDir, "pack");
  const tgzDir = path.join(workDir, "tgz");
  const brewDir = path.join(workDir, "brew");
  for (const dir of [binDir, packDir, tgzDir, brewDir]) fs.mkdirSync(dir, { recursive: true });

  const commitResult = await run("git", ["rev-parse", "--short", "HEAD"], { cwd: repoRoot });
  const commit = commitResult.stdout.trim() || "e2e0000";
  const buildDate = new Date().toISOString().replace(/\.\d+Z$/, "Z");
  const platformPackage = `@alibaba-group/ocr-${pk}`;
  const artifacts = {
    platformKey: pk,
    exe,
    platformPackage,
    bin: {},
    npm: {},
    brew: {},
  };

  const packHome = path.join(workDir, "homes", "pack");
  const npmToolEnv = npmBaseEnv(ctx, {
    name: "pack",
    home: packHome,
    prefix: null,
    pathExtra: [],
  });
  // Create the directory from the same literal path instead of reading HOME
  // back, which may be a Windows case variant on an inherited environment.
  fs.mkdirSync(packHome, { recursive: true });

  const npmBin = findOnPathFromEnv("npm", npmToolEnv);
  if (!npmBin) throw new Error("npm not found on PATH; cannot build E2E artifacts");
  const tarBin = findOnPathFromEnv("tar", npmToolEnv) || "tar";

  async function pack(stageDir) {
    const args = ["pack", "--json", "--pack-destination", tgzDir];
    const result = process.platform === "win32"
      ? await runOnWindowsCmd(npmBin, args, { cwd: stageDir, env: npmToolEnv, timeout: 180000 })
      : await run(npmBin, args, { cwd: stageDir, env: npmToolEnv, timeout: 180000 });
    if (result.code !== 0) {
      throw new Error(`npm pack failed in ${stageDir}: ${outputOf(result)}`);
    }
    let parsed;
    try {
      parsed = JSON.parse(result.stdout.trim());
    } catch (error) {
      throw new Error(`cannot parse npm pack output: ${result.stdout}`);
    }
    const entry = Array.isArray(parsed) ? parsed[0] : parsed;
    if (!entry || !entry.filename) {
      throw new Error(`npm pack produced no usable entry in ${stageDir}: ${JSON.stringify(parsed)}`);
    }
    const tgzPath = path.join(tgzDir, entry.filename);
    const buffer = fs.readFileSync(tgzPath);
    return {
      filename: entry.filename,
      path: tgzPath,
      size: buffer.length,
      shasum: crypto.createHash("sha1").update(buffer).digest("hex"),
      integrity: "sha512-" + crypto.createHash("sha512").update(buffer).digest("base64"),
    };
  }

  for (const version of [oldVersion, newVersion]) {
    const binaryPath = path.join(binDir, `ocr-${version}${exe}`);
    const build = await run(
      "go",
      [
        "build",
        "-ldflags",
        `-s -w -X main.Version=v${version} -X main.GitCommit=${commit} -X main.BuildDate=${buildDate}`,
        "-o",
        binaryPath,
        "./cmd/opencodereview",
      ],
      { cwd: repoRoot, timeout: 300000 }
    );
    if (build.code !== 0) throw new Error(`go build v${version} failed: ${outputOf(build)}`);
    if (process.platform !== "win32") fs.chmodSync(binaryPath, 0o755);
    artifacts.bin[version] = { path: binaryPath, sha256: sha256File(binaryPath) };

    // Root npm package staged from the publish file list, so the E2E tarball
    // always contains exactly what `npm publish` would ship.
    const mainStage = path.join(packDir, `main-${version}`);
    fs.mkdirSync(mainStage, { recursive: true });
    const rootManifest = JSON.parse(fs.readFileSync(path.join(repoRoot, "package.json"), "utf8"));
    for (const entry of rootManifest.files || []) {
      const source = path.join(repoRoot, entry);
      if (!fs.existsSync(source)) throw new Error(`package.json files entry is missing: ${entry}`);
      const dest = path.join(mainStage, entry);
      if (fs.statSync(source).isDirectory()) {
        fs.cpSync(source, dest, { recursive: true });
      } else {
        fs.mkdirSync(path.dirname(dest), { recursive: true });
        fs.copyFileSync(source, dest);
      }
    }
    const mainManifest = {
      ...rootManifest,
      name: PACKAGE_NAME,
      version,
      optionalDependencies: Object.fromEntries(
        Object.keys(rootManifest.optionalDependencies || {}).map((name) => [name, version])
      ),
    };
    delete mainManifest.devDependencies;
    fs.writeFileSync(path.join(mainStage, "package.json"), JSON.stringify(mainManifest, null, 2) + "\n");
    const mainPacked = await pack(mainStage);

    // Host platform package.
    const platformStage = path.join(packDir, `platform-${version}`);
    const platformBin = path.join(platformStage, "bin");
    fs.mkdirSync(platformBin, { recursive: true });
    const platformManifest = JSON.parse(
      fs.readFileSync(path.join(repoRoot, "npm", pk, "package.json"), "utf8")
    );
    platformManifest.name = platformPackage;
    platformManifest.version = version;
    fs.writeFileSync(path.join(platformStage, "package.json"), JSON.stringify(platformManifest, null, 2) + "\n");
    const binName = process.platform === "win32" ? "opencodereview.exe" : "opencodereview";
    fs.copyFileSync(binaryPath, path.join(platformBin, binName));
    if (process.platform !== "win32") fs.chmodSync(path.join(platformBin, binName), 0o755);
    const platformPacked = await pack(platformStage);

    artifacts.npm[version] = {
      main: { ...mainPacked, manifest: mainManifest },
      platform: { ...platformPacked, manifest: platformManifest },
    };

    // Homebrew tarball (macOS only; the tap formula installs the prebuilt
    // binary that the same source tree produced).
    if (process.platform === "darwin") {
      const brewStage = path.join(packDir, `brew-${version}`);
      fs.mkdirSync(brewStage, { recursive: true });
      const brewBin = path.join(brewStage, "ocr");
      fs.copyFileSync(binaryPath, brewBin);
      fs.chmodSync(brewBin, 0o755);
      const brewTar = path.join(brewDir, `ocr-${version}.tgz`);
      const tar = await run(tarBin, ["-czf", brewTar, "-C", brewStage, "ocr"], { timeout: 120000 });
      if (tar.code !== 0) throw new Error(`tar for brew v${version} failed: ${outputOf(tar)}`);
      artifacts.brew[version] = {
        path: brewTar,
        sha256: sha256File(brewTar),
        url: `${registry.url}/brew/ocr-${version}.tgz`,
      };
    }
  }

  // Register the main package, the host platform package, and manifests for
  // the other platform packages so npm can resolve optionalDependencies and
  // skip the ones that do not match this runner.
  const mainVersions = {};
  for (const version of [oldVersion, newVersion]) {
    const packed = artifacts.npm[version].main;
    mainVersions[version] = {
      ...packed.manifest,
      __tarball: packed.filename,
      __shasum: packed.shasum,
      __integrity: packed.integrity,
    };
  }
  registry.addPackage(PACKAGE_NAME, { latest: newVersion, versions: mainVersions });

  const platformDirs = fs.readdirSync(path.join(repoRoot, "npm")).filter((entry) => {
    return fs.existsSync(path.join(repoRoot, "npm", entry, "package.json"));
  });
  for (const dir of platformDirs) {
    const name = `@alibaba-group/ocr-${dir}`;
    const baseManifest = JSON.parse(fs.readFileSync(path.join(repoRoot, "npm", dir, "package.json"), "utf8"));
    const versions = {};
    for (const version of [oldVersion, newVersion]) {
      const manifest = { ...baseManifest, name, version };
      if (dir === pk) {
        const packed = artifacts.npm[version].platform;
        manifest.__tarball = packed.filename;
        manifest.__shasum = packed.shasum;
        manifest.__integrity = packed.integrity;
      } else {
        manifest.__tarball = `missing-${dir}-${version}.tgz`;
        manifest.__shasum = "0000000000000000000000000000000000000000";
        manifest.__integrity = "sha512-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA==";
      }
      versions[version] = manifest;
    }
    registry.addPackage(name, { latest: newVersion, versions });
  }

  return artifacts;
}
