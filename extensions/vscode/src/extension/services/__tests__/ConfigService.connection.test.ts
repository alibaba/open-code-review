// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { createServer, Server } from 'http';
import { mkdtempSync, mkdirSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'fs';
import * as os from 'os';
import { join } from 'path';
import { CliService } from '../CliService';
import { ConfigService } from '../ConfigService';
import { getShellEnv } from '../shellEnv';

jest.mock('../shellEnv', () => ({
  getShellEnv: jest.fn(),
  resolveBin: (name: string) => name,
}));

jest.mock('os', () => {
  const actual = jest.requireActual('os');
  return { ...actual, homedir: jest.fn(actual.homedir), tmpdir: jest.fn(actual.tmpdir) };
});

let directory: string;
let userHome: string;
let draftParent: string;
let configPath: string;
let server: Server;
let received: Array<Record<string, unknown>>;
let cli: CliService;
let config: ConfigService;

beforeEach(async () => {
  directory = mkdtempSync(join(jest.requireActual('os').tmpdir(), 'ocr-connection-'));
  userHome = join(directory, 'user');
  draftParent = join(directory, 'drafts');
  mkdirSync(join(userHome, '.opencodereview'), { recursive: true });
  mkdirSync(draftParent);
  received = [];
  server = createServer((req, res) => {
    let body = '';
    req.setEncoding('utf8');
    req.on('data', (chunk) => { body += chunk; });
    req.on('end', () => {
      received.push({ ...JSON.parse(body), authorization: req.headers.authorization });
      res.end('ok');
    });
  });
  await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
  const address = server.address() as { port: number };
  configPath = join(userHome, '.opencodereview', 'config.json');
  writeFileSync(configPath, JSON.stringify({
    provider: 'fixture',
    custom_providers: { fixture: {
      url: `http://127.0.0.1:${address.port}/`, protocol: 'openai', model: 'saved-model', api_key: 'fixture-key',
    } },
  }));
  writeFileSync(join(userHome, 'credential'), 'fixture-key');
  writeFileSync(join(directory, 'credential.cjs'), [
    "const fs = require('fs');",
    "const path = require('path');",
    "process.stdout.write(fs.readFileSync(path.join(require('os').homedir(), 'credential')));",
  ].join('\n'));
  // Node runs the CLI's first argument as a script. This child implements the
  // old/new storage contracts and invokes a real helper before the HTTP call.
  writeFileSync(join(directory, 'llm'), [
    "const fs = require('fs'), path = require('path'), os = require('os');",
    "const home = os.homedir();",
    "const storage = process.env.FIXTURE_OCR_HOME === '1' && process.env.OCR_HOME || path.join(home, '.opencodereview');",
    "const cfg = JSON.parse(fs.readFileSync(path.join(storage, 'config.json'), 'utf8'));",
    'const entry = cfg.custom_providers[cfg.provider];',
    "const key = entry.api_key || require('child_process').execSync(entry.api_key_cmd, { encoding: 'utf8' }).trim();",
    "const req = require('http').request(entry.url, { method: 'POST', headers: { Authorization: 'Bearer ' + key } }, (res) => {",
    '  res.resume(); res.on("end", () => { process.exitCode = res.statusCode === 200 ? 0 : 1; });',
    '});',
    'req.on("error", () => { process.exitCode = 1; });',
    'req.end(JSON.stringify({ model: entry.model, home, profile: process.env.USERPROFILE, storage }));',
  ].join('\n'));
  (getShellEnv as jest.Mock).mockReturnValue({
    PATH: process.env.PATH, HOME: userHome, USERPROFILE: userHome, FIXTURE_OCR_HOME: '1',
  });
  (os.homedir as jest.Mock).mockReturnValue(userHome);
  (os.tmpdir as jest.Mock).mockReturnValue(draftParent);
  jest.spyOn(process, 'cwd').mockReturnValue(directory);
  cli = new CliService(process.execPath);
  config = new ConfigService(cli);
});

afterEach(async () => {
  await new Promise<void>((resolve) => server.close(() => resolve()));
  jest.restoreAllMocks();
  rmSync(directory, { recursive: true, force: true });
});

function cacheVersion(version: string) {
  jest.spyOn(cli, 'getCachedEnvironment').mockReturnValue({
    node: { ok: true }, npm: { ok: true }, ocr: { ok: true, version },
  });
}

function useCredentialCommand() {
  const saved = JSON.parse(readFileSync(configPath, 'utf8'));
  delete saved.custom_providers.fixture.api_key;
  saved.custom_providers.fixture.api_key_cmd = `"${process.execPath}" "${join(directory, 'credential.cjs')}"`;
  writeFileSync(configPath, JSON.stringify(saved));
}

async function testDraft() {
  const before = readFileSync(configPath);
  const result = await config.testWithEntries([{ key: 'model', value: 'draft-model' }]);
  expect(readFileSync(configPath)).toEqual(before);
  expect(readdirSync(draftParent)).toEqual([]);
  return result;
}

it.each(['1.14.5', '1.15.0', '2.0.0'])(
  'preserves the helper home while testing an unsaved draft with CLI %s', async (version) => {
    cacheVersion(`open-code-review v${version} (fixture) linux/amd64`);
    useCredentialCommand();
    const probe = jest.spyOn(cli as any, 'probeCommand');
    expect(await testDraft()).toEqual({ ok: true });
    expect(received).toEqual([expect.objectContaining({
      model: 'draft-model', home: userHome, profile: userHome, authorization: 'Bearer fixture-key',
    })]);
    expect(received[0].storage).not.toBe(join(userHome, '.opencodereview'));
    expect(probe).not.toHaveBeenCalled();
  },
);

it.each([
  ['open-code-review v1.14.4 (fixture) linux/amd64', false],
  ['open-code-review v1.14.5-rc.1 (fixture) linux/amd64', true],
  ['open-code-review v0.0.0-unknown (fixture) linux/amd64', true],
  ['unidentified build', true],
] as const)('keeps legacy draft isolation for %s', async (version, supportsStorage) => {
  cacheVersion(version);
  (getShellEnv as jest.Mock).mockReturnValue({
    PATH: process.env.PATH, HOME: userHome, USERPROFILE: userHome,
    FIXTURE_OCR_HOME: supportsStorage ? '1' : '0',
  });
  expect(await testDraft()).toEqual({ ok: true });
  expect(received).toEqual([expect.objectContaining({ model: 'draft-model', authorization: 'Bearer fixture-key' })]);
  expect(received[0].home).not.toBe(userHome);
});

it('probes the configured CLI when an environment version is not cached', async () => {
  const probe = jest.spyOn(cli as any, 'probeCommand').mockResolvedValue({
    ok: true, version: 'open-code-review v1.14.8 (fixture) linux/amd64',
  });
  useCredentialCommand();
  expect(await testDraft()).toEqual({ ok: true });
  expect(probe).toHaveBeenCalledTimes(1);
  expect(probe).toHaveBeenCalledWith(process.execPath);
  expect(received[0]).toMatchObject({ model: 'draft-model', home: userHome });
});

it('uses the saved configuration without probing when no draft was supplied', async () => {
  const probe = jest.spyOn(cli as any, 'probeCommand');
  expect(await cli.testConnection()).toEqual({ ok: true });
  expect(received[0]).toMatchObject({ model: 'saved-model', home: userHome });
  expect(probe).not.toHaveBeenCalled();
});

it.each(['1.14.5', '1.14.4'])(
  'keeps the Windows profile environment compatible with CLI %s', async (version) => {
    cacheVersion(`open-code-review v${version} (fixture) windows/amd64`);
    const platform = Object.getOwnPropertyDescriptor(process, 'platform')!;
    Object.defineProperty(process, 'platform', { value: 'win32' });
    const run = jest.spyOn(cli, 'runRaw').mockResolvedValue('ok');
    try {
      expect(await testDraft()).toEqual({ ok: true });
      const env = run.mock.calls[0][3]!;
      if (version === '1.14.5') {
        expect(env.HOME).toBeUndefined();
        expect(env.USERPROFILE).toBeUndefined();
        expect(env.OCR_HOME).toContain(draftParent);
      } else {
        expect(env.HOME).toContain(draftParent);
        expect(env.USERPROFILE).toBe(env.HOME);
        expect(env.OCR_HOME).toBeUndefined();
      }
    } finally {
      Object.defineProperty(process, 'platform', platform);
    }
  },
);
