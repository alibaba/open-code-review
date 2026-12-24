// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

// Shared helpers for the update E2E harness: process execution, a minimal
// local npm registry, artifact building (binaries, npm tarballs, Homebrew
// tarballs), and isolated Node/npm environments.

import { spawn } from "node:child_process";
import crypto from "node:crypto";
import fs from "node:fs";
import http from "node:http";
import path from "node:path";
import { fileURLToPath } from "node:url";

export const REPO_ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..", "..");

export const PACKAGE_NAME = "@alibaba-group/open-code-review";

export function platformKey() {
  if (!["linux", "darwin", "win32"].includes(process.platform)) {
    throw new Error(`unsupported platform: ${process.platform}`);
  }
  if (!["x64", "arm64"].includes(process.arch)) {
    throw new Error(`unsupported architecture: ${process.arch}`);
  }
  return `${process.platform}-${process.arch}`;
}

export function goTarget() {
  return {
    goos: process.platform === "win32" ? "windows" : process.platform,
    goarch: process.arch === "x64" ? "amd64" : "arm64",
  };
}

export function sleep(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

export function sha256File(target) {
  return crypto.createHash("sha256").update(fs.readFileSync(target)).digest("hex");
}

export function rmrf(target) {
  fs.rmSync(target, { recursive: true, force: true, maxRetries: 10, retryDelay: 100 });
}

export function quoteWinToken(value) {
  const text = String(value);
  if (/^[A-Za-z0-9_@+=:,./\\-]+$/.test(text)) return text;
  return `"${text.replace(/"/g, '""')}"`;
}

function spawnCollect(command, args, options = {}) {
  return new Promise((resolve) => {
    const child = spawn(command, args, {
      cwd: options.cwd,
      env: options.env,
      stdio: ["ignore", "pipe", "pipe"],
      windowsVerbatimArguments: options.windowsVerbatimArguments,
      detached: options.detached,
    });
    let stdout = "";
    let stderr = "";
    let settled = false;
    const timer = setTimeout(() => {
      if (settled) return;
      settled = true;
      killTree(child);
      resolve({
        code: null,
        signal: "TIMEOUT",
        stdout,
        stderr,
        error: new Error(`timed out after ${options.timeout || 180000}ms`),
      });
    }, options.timeout || 180000);
    child.stdout.on("data", (chunk) => (stdout += chunk.toString()));
    child.stderr.on("data", (chunk) => (stderr += chunk.toString()));
    child.on("error", (error) => {
      if (settled) return;
      settled = true;
      clearTimeout(timer);
      resolve({ code: null, signal: null, stdout, stderr, error });
    });
    child.on("close", (code, signal) => {
      if (settled) return;
      settled = true;
      clearTimeout(timer);
      resolve({ code, signal, stdout, stderr, error: null });
    });
  });
}

export async function run(command, args, options = {}) {
  const started = Date.now();
  const result = await spawnCollect(command, args, options);
  return {
    ...result,
    durationMs: Date.now() - started,
    display: options.display || [command, ...args].join(" "),
  };
}

export function start(command, args, options = {}) {
  const child = spawn(command, args, {
    cwd: options.cwd,
    env: options.env,
    stdio: ["ignore", "pipe", "pipe"],
    detached: options.detached,
  });
  const state = { stdout: "", stderr: "", child };
  child.stdout.on("data", (chunk) => (state.stdout += chunk.toString()));
  child.stderr.on("data", (chunk) => (state.stderr += chunk.toString()));
  const done = new Promise((resolve) => {
    child.on("error", (error) => resolve({ code: null, signal: null, error }));
    child.on("close", (code, signal) => resolve({ code, signal, error: null }));
  });
  state.done = done.then((result) => ({ ...state, ...result }));
  state.kill = (signal = "SIGTERM") => killTree(child, signal);
  return state;
}

export function killTree(child, signal = "SIGTERM") {
  if (!child || child.exitCode !== null || child.killed) return;
  if (process.platform === "win32") {
    spawn("taskkill", ["/pid", String(child.pid), "/T", "/F"], { stdio: "ignore" });
    return;
  }
  try {
    process.kill(-child.pid, signal);
  } catch (_) {
    try {
      child.kill(signal);
    } catch (_) {}
  }
}

export function outputOf(result) {
  return [result.stdout, result.stderr].map((part) => String(part || "").trim()).filter(Boolean).join("\n");
}

export function findOnPath(name, pathValue, pathExt = "") {
  const extensions = process.platform === "win32"
    ? (pathExt || ".COM;.EXE;.BAT;.CMD").split(";").filter(Boolean)
    : [""];
  for (const dir of String(pathValue || "").split(path.delimiter)) {
    if (!dir) continue;
    for (const ext of extensions) {
      const candidate = path.join(dir, name + ext);
      try {
        if (fs.statSync(candidate).isFile()) return candidate;
      } catch (_) {}
    }
  }
  return null;
}

// runOnWindowsCmd invokes a Windows command line through cmd.exe so .cmd
// shims (npm and the npm-installed ocr) behave the way they do for a user.
// Wraps the command line in quotes with windowsVerbatimArguments so cmd.exe
// receives it exactly as built, the same way Node's own shell mode does. This
// keeps quoted arguments containing spaces intact.
export function runOnWindowsCmd(command, args, options = {}) {
  const comspec = process.env.ComSpec || "cmd.exe";
  const line = [command, ...args].map(quoteWinToken).join(" ");
  return run(comspec, ["/d", "/s", "/c", `"${line}"`], {
    ...options,
    windowsVerbatimArguments: true,
    display: options.display || line,
  });
}

export function startOnWindowsCmd(command, args, options = {}) {
  const comspec = process.env.ComSpec || "cmd.exe";
  const line = [command, ...args].map(quoteWinToken).join(" ");
  return start(comspec, ["/d", "/s", "/c", `"${line}"`], {
    ...options,
    windowsVerbatimArguments: true,
    display: options.display || line,
  });
}

// Minimal npm registry that serves real packuments and tarballs produced by
// npm pack. It also serves the Homebrew download endpoints and supports
// delaying or failing specific downloads for concurrency and retry scenarios.
export class LocalRegistry {
  constructor({ tarballDir, brewDir }) {
    this.tarballDir = tarballDir;
    this.brewDir = brewDir;
    this.packages = new Map();
    this.log = [];
    this.tarballHits = [];
    this.behavior = { delayMs: 0, delayMatch: null, failCount: 0, failMatch: null, failPattern: null };
    this.server = null;
    this.url = null;
  }

  addPackage(name, versions) {
    const doc = {
      name,
      "dist-tags": { latest: versions.latest },
      versions: {},
    };
    for (const [version, manifest] of Object.entries(versions.versions)) {
      doc.versions[version] = {
        ...manifest,
        dist: {
          tarball: `${this.url}/-/tarballs/${manifest.__tarball}`,
          shasum: manifest.__shasum,
          integrity: manifest.__integrity,
        },
      };
      delete doc.versions[version].__tarball;
      delete doc.versions[version].__shasum;
      delete doc.versions[version].__integrity;
    }
    this.packages.set(name, doc);
  }

  setBehavior(behavior) {
    this.behavior = { delayMs: 0, delayMatch: null, failCount: 0, failMatch: null, failPattern: null, ...behavior };
  }

  resetBehavior() {
    this.behavior = { delayMs: 0, delayMatch: null, failCount: 0, failMatch: null, failPattern: null };
  }

  match(matcher, value) {
    if (!matcher) return false;
    if (matcher instanceof RegExp) return matcher.test(value);
    if (typeof matcher === "function") return matcher(value);
    return String(value).includes(String(matcher));
  }

  async handle(req, res) {
    const url = new URL(req.url, "http://127.0.0.1");
    const pathname = decodeURIComponent(url.pathname);
    this.log.push(`${req.method} ${pathname}`);
    if (req.method !== "GET" && req.method !== "HEAD") {
      req.resume();
      req.on("end", () => {
        res.writeHead(200, { "content-type": "application/json" });
        res.end("{}");
      });
      return;
    }
    if (pathname.startsWith("/-/tarballs/")) {
      const name = pathname.slice("/-/tarballs/".length);
      this.tarballHits.push(name);
      if (this.behavior.failCount > 0 && this.match(this.behavior.failMatch || this.behavior.failPattern, name)) {
        this.behavior.failCount -= 1;
        res.writeHead(500, { "content-type": "text/plain" });
        res.end("injected registry failure");
        return;
      }
      if (this.behavior.delayMs > 0 && this.match(this.behavior.delayMatch || this.behavior.delayPattern, name)) {
        await sleep(this.behavior.delayMs);
      }
      const file = path.join(this.tarballDir, name);
      if (fs.existsSync(file)) {
        res.writeHead(200, { "content-type": "application/octet-stream" });
        res.end(fs.readFileSync(file));
      } else {
        res.writeHead(404, { "content-type": "application/json" });
        res.end('{"error":"tarball not found"}');
      }
      return;
    }
    if (pathname.startsWith("/brew/")) {
      const name = pathname.slice("/brew/".length);
      this.tarballHits.push(name);
      if (this.behavior.failCount > 0 && this.match(this.behavior.failMatch || this.behavior.failPattern, name)) {
        this.behavior.failCount -= 1;
        res.writeHead(500, { "content-type": "text/plain" });
        res.end("injected download failure");
        return;
      }
      if (this.behavior.delayMs > 0 && this.match(this.behavior.delayMatch || this.behavior.delayPattern, name)) {
        await sleep(this.behavior.delayMs);
      }
      const file = path.join(this.brewDir, name);
      if (fs.existsSync(file)) {
        res.writeHead(200, { "content-type": "application/octet-stream" });
        res.end(fs.readFileSync(file));
      } else {
        res.writeHead(404, { "content-type": "text/plain" });
        res.end("not found");
      }
      return;
    }
    if (pathname === "/-/ping") {
      res.writeHead(200, { "content-type": "application/json" });
      res.end("{}");
      return;
    }
    if (pathname.startsWith("/-/")) {
      res.writeHead(200, { "content-type": "application/json" });
      res.end("{}");
      return;
    }
    const segments = pathname.slice(1).split("/");
    let tag = null;
    let name = pathname.slice(1);
    const last = segments[segments.length - 1];
    if (last === "latest" || last === "next") {
      tag = last;
      name = segments.slice(0, -1).join("/");
    }
    const doc = this.packages.get(name);
    if (!doc) {
      res.writeHead(404, { "content-type": "application/json" });
      res.end('{"error":"package not found"}');
      return;
    }
    if (tag) {
      const version = doc["dist-tags"][tag];
      if (!version) {
        res.writeHead(404, { "content-type": "application/json" });
        res.end('{"error":"tag not found"}');
        return;
      }
      res.writeHead(200, { "content-type": "application/json" });
      res.end(JSON.stringify(doc.versions[version]));
      return;
    }
    res.writeHead(200, { "content-type": "application/json" });
    res.end(JSON.stringify(doc));
  }

  async start() {
    this.server = http.createServer((req, res) => {
      this.handle(req, res).catch((error) => {
        res.writeHead(500, { "content-type": "text/plain" });
        res.end(String(error && error.message));
      });
    });
    await new Promise((resolve) => this.server.listen(0, "127.0.0.1", resolve));
    this.url = `http://127.0.0.1:${this.server.address().port}`;
    return this;
  }

  async stop() {
    if (!this.server) return;
    await new Promise((resolve) => this.server.close(resolve));
    this.server = null;
  }
}
