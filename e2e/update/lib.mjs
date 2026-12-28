// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

// Shared helpers for the update E2E harness: process execution, a minimal
// local npm registry, artifact building (binaries, npm tarballs, Homebrew
// tarballs), and isolated Node/npm environments.

import { spawn, spawnSync } from "node:child_process";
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

export function sleep(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

export function sha256File(target) {
  return crypto.createHash("sha256").update(fs.readFileSync(target)).digest("hex");
}

export function rmrf(target) {
  fs.rmSync(target, { recursive: true, force: true, maxRetries: 10, retryDelay: 100 });
}

// Quotes one token for a cmd.exe command line. cmd.exe has no doubled-quote
// escape inside a quoted string, so a token containing a double quote (or a
// percent sign, which cmd.exe expands even inside quotes) cannot be passed
// through the shell form and is rejected instead of being misquoted.
export function quoteWinToken(value) {
  const text = String(value);
  // An empty quoted token is silently dropped by cmd.exe, so an intended empty
  // argument would disappear; reject it instead of misquoting it.
  if (text === "") {
    throw new Error("cannot quote an empty Windows command argument");
  }
  if (/^[A-Za-z0-9_@+=:,./\\-]+$/.test(text)) return text;
  if (text.includes('"') || text.includes("%")) {
    throw new Error(`cannot quote a Windows command argument containing a double quote or percent sign: ${text}`);
  }
  return `"${text}"`;
}

// cmd.exe is resolved from the system directory rather than PATH so a cmd.exe
// in the working directory cannot be picked up.
function windowsComspec() {
  // Trust an inherited ComSpec only when it is an absolute path to a real
  // file; a relative value like "cmd.exe" would be resolved through PATH/cwd.
  const configured = process.env.ComSpec;
  if (configured && path.isAbsolute(configured) && fs.existsSync(configured)) return configured;
  const systemRoot = process.env.SystemRoot || process.env.windir || "C:\\Windows";
  return path.win32.join(systemRoot, "System32", "cmd.exe");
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
      clearTimeout(timer);
      // The caller has already given up on the result, so terminate the child
      // group immediately: SIGTERM alone would let a child that traps it keep
      // running after the timeout resolved.
      killTree(child, "SIGKILL", { detached: Boolean(options.detached) });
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
    windowsVerbatimArguments: options.windowsVerbatimArguments,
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
  state.kill = (signal = "SIGTERM") => killTree(child, signal, { detached: Boolean(options.detached) });
  return state;
}

// killTree terminates a child and its descendants. A detached child leads its
// own process group, so signalling -pid reaches grandchildren such as npm's
// node processes. For a non-detached child, -pid would be an unrelated group
// (or the harness's own group), so only the child itself is signalled.
export function killTree(child, signal = "SIGTERM", { detached = false } = {}) {
  if (!child) return;
  if (process.platform === "win32") {
    // taskkill /T reaps descendants even after cmd.exe itself has exited, and
    // it is harmless when the tree is already gone, so do not gate it on the
    // direct child's exit state. Run it synchronously: the asynchronous spawn
    // let cmd.exe exit (and `done` resolve) while npm's node grandchildren were
    // still terminating, so the next step could observe a half-removed package.
    if (child.pid) spawnSync("taskkill", ["/pid", String(child.pid), "/T", "/F"], { stdio: "ignore" });
    return;
  }
  // Elsewhere only an exited child is skipped; `killed` merely records that a
  // signal was sent to the direct child and says nothing about descendants.
  if (child.exitCode !== null || child.signalCode !== null) return;
  if (!detached) {
    try {
      child.kill(signal);
    } catch (_) {}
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

// Waits for a process started with start() to exit within timeoutMs. A child
// whose descendants keep its stdio open would otherwise wait forever, so the
// timeout force-kills the group and reports the timeout to the caller.
export async function waitForExit(state, timeoutMs = 15000, label = "process") {
  let timer = null;
  const timeout = new Promise((resolve) => {
    timer = setTimeout(() => {
      state.kill?.("SIGKILL");
      resolve({
        code: null,
        signal: "TIMEOUT",
        error: new Error(`${label} did not exit within ${timeoutMs}ms`),
        timedOut: true,
      });
    }, timeoutMs);
  });
  // Normalize the completed result so callers can always test `timedOut`
  // instead of relying on a property that only the timeout branch carries.
  const result = await Promise.race([
    state.done.then((value) => ({ ...value, timedOut: false })),
    timeout,
  ]);
  if (timer) clearTimeout(timer);
  return result;
}

// Polls check() until it returns a truthy value or timeoutMs elapses.
export async function waitFor(check, timeoutMs = 15000, intervalMs = 100) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    const value = await check();
    if (value) return value;
    await sleep(intervalMs);
  }
  return null;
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

// windowsCmdInvocation builds the cmd.exe invocation shared by
// runOnWindowsCmd and startOnWindowsCmd: resolve comspec, quote every token,
// and wrap the line in quotes with windowsVerbatimArguments so cmd.exe
// receives it exactly as built, the same way Node's own shell mode does. The
// quoting/wrapping logic is security-sensitive, so both variants use this one
// helper instead of keeping separate copies that can drift apart.
export function windowsCmdInvocation(command, args, options = {}) {
  const comspec = windowsComspec();
  const line = [command, ...args].map(quoteWinToken).join(" ");
  return {
    comspec,
    argv: ["/d", "/s", "/c", `"${line}"`],
    options: {
      ...options,
      windowsVerbatimArguments: true,
      display: options.display || line,
    },
  };
}

// runOnWindowsCmd invokes a Windows command line through cmd.exe so .cmd
// shims (npm and the npm-installed ocr) behave the way they do for a user.
export function runOnWindowsCmd(command, args, options = {}) {
  const invocation = windowsCmdInvocation(command, args, options);
  return run(invocation.comspec, invocation.argv, invocation.options);
}

export function startOnWindowsCmd(command, args, options = {}) {
  const invocation = windowsCmdInvocation(command, args, options);
  return start(invocation.comspec, invocation.argv, invocation.options);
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
    this.behavior = { delayMs: 0, delayMatch: null, failCount: 0, failMatch: null };
    this.server = null;
    this.url = null;
  }

  // addPackage embeds this.url in every packument, so the registry must be
  // listening first. Fail loudly instead of emitting "null/-/tarballs/..." URLs.
  requireUrl() {
    if (!this.url) throw new Error("LocalRegistry.start() must be called before addPackage()");
    return this.url;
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
          tarball: `${this.requireUrl()}/-/tarballs/${manifest.__tarball}`,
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
    this.behavior = { delayMs: 0, delayMatch: null, failCount: 0, failMatch: null, ...behavior };
  }

  resetBehavior() {
    this.behavior = { delayMs: 0, delayMatch: null, failCount: 0, failMatch: null };
  }

  match(matcher, value) {
    if (!matcher) return false;
    if (matcher instanceof RegExp) return matcher.test(value);
    if (typeof matcher === "function") return matcher(value);
    return String(value).includes(String(matcher));
  }

  async handle(req, res) {
    // URL parsing can fail for a malformed request target as well as percent
    // decoding; both are client errors, never a 500 that kills the harness.
    let pathname;
    try {
      const url = new URL(req.url, "http://127.0.0.1");
      pathname = decodeURIComponent(url.pathname);
    } catch (_) {
      res.writeHead(400, { "content-type": "text/plain" });
      res.end("malformed request path");
      return;
    }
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
      await this.serveFile(res, this.tarballDir, name, "injected registry failure", {
        type: "application/json",
        body: '{"error":"tarball not found"}',
      });
      return;
    }
    if (pathname.startsWith("/brew/")) {
      const name = pathname.slice("/brew/".length);
      await this.serveFile(res, this.brewDir, name, "injected download failure", {
        type: "text/plain",
        body: "not found",
      });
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

  // Serves one file from a local directory, applying the configured failure
  // and delay injections. Both the npm tarball and Homebrew download endpoints
  // share this path.
  async serveFile(res, dir, name, failureText, notFound) {
    this.tarballHits.push(name);
    if (this.behavior.failCount > 0 && this.match(this.behavior.failMatch, name)) {
      this.behavior.failCount -= 1;
      res.writeHead(500, { "content-type": "text/plain" });
      res.end(failureText);
      return;
    }
    if (this.behavior.delayMs > 0 && this.match(this.behavior.delayMatch, name)) {
      await sleep(this.behavior.delayMs);
    }
    // The request path is decoded and user-controlled; never serve a file
    // outside the configured directory.
    const resolvedDir = path.resolve(dir);
    const file = path.resolve(resolvedDir, name);
    if (!file.startsWith(resolvedDir + path.sep)) {
      res.writeHead(400, { "content-type": "text/plain" });
      res.end("invalid file path");
      return;
    }
    if (fs.existsSync(file)) {
      res.writeHead(200, { "content-type": "application/octet-stream" });
      res.end(fs.readFileSync(file));
      return;
    }
    res.writeHead(404, { "content-type": notFound.type });
    res.end(notFound.body);
  }

  async start() {
    this.server = http.createServer((req, res) => {
      this.handle(req, res).catch((error) => {
        // handle() may throw after a response header was already sent (for
        // example a read error in serveFile); writing 500 then would throw
        // ERR_HTTP_HEADERS_SENT and mask the original failure.
        if (!res.headersSent) {
          res.writeHead(500, { "content-type": "text/plain" });
        }
        res.end(String(error && error.message));
      });
    });
    await new Promise((resolve) => this.server.listen(0, "127.0.0.1", resolve));
    this.url = `http://127.0.0.1:${this.server.address().port}`;
    return this;
  }

  async stop() {
    if (!this.server) return;
    const server = this.server;
    this.server = null;
    this.url = null;
    // npm keeps HTTP connections alive, so close() alone can wait forever for
    // idle keep-alive sockets to time out.
    server.closeAllConnections?.();
    await new Promise((resolve) => server.close(resolve));
  }
}
