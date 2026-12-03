// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'fs';
import * as os from 'os';
import { join } from 'path';
import { buildOfficialSaveEntries } from '@shared/configUtils';
import { CliService } from '../CliService';
import { ConfigService } from '../ConfigService';
import { getShellEnv } from '../shellEnv';

jest.mock('../shellEnv', () => ({
  getShellEnv: jest.fn(),
  resolveBin: (name: string) => name,
}));

jest.mock('os', () => {
  const actual = jest.requireActual('os');
  return { ...actual, homedir: jest.fn(actual.homedir) };
});

let directory: string;
let configPath: string;
let cli: CliService;
let config: ConfigService;
let run: jest.SpyInstance;
let pending: Promise<unknown>[];

beforeEach(() => {
  directory = mkdtempSync(join(os.tmpdir(), 'ocr-config-writes-'));
  const home = join(directory, 'home');
  mkdirSync(join(home, '.opencodereview'), { recursive: true });
  configPath = join(home, '.opencodereview', 'config.json');
  writeFileSync(configPath, JSON.stringify({
    provider: 'openai',
    providers: { openai: { model: 'original-model', api_key: 'original-key' } },
    custom_providers: { fixture: { model: 'original-custom-model', url: 'https://example.test' } },
    language: 'English',
  }));
  // Node runs the CLI's first argument as a script. Each child performs the
  // CLI's independent read/modify/write, with a barrier before the first write.
  writeFileSync(join(directory, 'config'), [
    "const fs = require('fs'), path = require('path');",
    "const file = path.join(require('os').homedir(), '.opencodereview', 'config.json');",
    'const [, key, value] = process.argv.slice(2);',
    "const data = JSON.parse(fs.readFileSync(file, 'utf8'));",
    'async function main() {',
    "  if (value === process.env.FIXTURE_PAUSE_VALUE && !fs.existsSync('ready')) {",
    "    fs.writeFileSync('ready', '');",
    "    while (!fs.existsSync('release')) await new Promise((resolve) => setTimeout(resolve, 5));",
    '  }',
    "  if (value === 'fixture-failure') { console.error('Error: fixture config failure'); process.exitCode = 1; return; }",
    "  const parts = key.split('.');",
    '  let entry = data;',
    '  for (const part of parts.slice(0, -1)) entry = entry[part] ??= {};',
    '  entry[parts[parts.length - 1]] = value;',
    '  fs.writeFileSync(file, JSON.stringify(data));',
    '}',
    'main().catch((error) => { console.error(error); process.exitCode = 1; });',
  ].join('\n'));
  (getShellEnv as jest.Mock).mockReturnValue({
    PATH: process.env.PATH, HOME: home, USERPROFILE: home, FIXTURE_PAUSE_VALUE: 'openai',
  });
  (os.homedir as jest.Mock).mockReturnValue(home);
  jest.spyOn(process, 'cwd').mockReturnValue(directory);
  cli = new CliService(process.execPath);
  run = jest.spyOn(cli, 'runRaw');
  config = new ConfigService(cli);
  pending = [];
});

afterEach(async () => {
  writeFileSync(join(directory, 'release'), '');
  await Promise.allSettled(pending);
  jest.restoreAllMocks();
  rmSync(directory, { recursive: true, force: true });
});

async function pauseFirst(write: Promise<unknown>): Promise<void> {
  pending.push(write);
  const deadline = Date.now() + 5000;
  while (!existsSync(join(directory, 'ready'))) {
    if (Date.now() > deadline) throw new Error('config child did not reach the write barrier');
    await new Promise((resolve) => setTimeout(resolve, 5));
  }
}

async function finishAfterFirst(next: Promise<unknown>, initialCalls: number): Promise<void> {
  pending.push(next);
  await new Promise<void>((resolve) => setImmediate(resolve));
  // If the second operation starts early, let it finish before releasing the
  // stale writer. A queued operation cannot start until the barrier is released.
  if (run.mock.calls.length > initialCalls) await next;
  writeFileSync(join(directory, 'release'), '');
  await Promise.all(pending);
}

function saved(): Record<string, any> {
  return JSON.parse(readFileSync(configPath, 'utf8'));
}

it('keeps a newer provider save after an older save finishes late', async () => {
  await pauseFirst(config.setMany(buildOfficialSaveEntries('openai', 'older-model', 'older-key', true)));
  const initialCalls = run.mock.calls.length;
  await finishAfterFirst(
    config.setMany(buildOfficialSaveEntries('openai', 'newer-model', 'newer-key', true)),
    initialCalls,
  );
  expect(saved()).toMatchObject({
    provider: 'openai', providers: { openai: { model: 'newer-model', api_key: 'newer-key' } },
    language: 'English',
  });
});

it('keeps an activation requested during a provider save', async () => {
  await pauseFirst(config.setMany(buildOfficialSaveEntries('openai', 'saved-model', '', false)));
  const initialCalls = run.mock.calls.length;
  await finishAfterFirst(config.set('provider', 'fixture'), initialCalls);
  expect(saved()).toMatchObject({
    provider: 'fixture', providers: { openai: { model: 'saved-model' } },
  });
});

it('does not recreate a provider deleted while its save is in flight', async () => {
  (getShellEnv as jest.Mock).mockReturnValue({
    ...getShellEnv(), FIXTURE_PAUSE_VALUE: 'older-model',
  });
  await pauseFirst(config.setMany([{ key: 'custom_providers.fixture.model', value: 'older-model' }]));
  const deletion = Promise.resolve(config.deleteCustomProvider('fixture'));
  pending.push(deletion);
  writeFileSync(join(directory, 'release'), '');
  await Promise.all(pending);
  expect(saved().custom_providers).toBeUndefined();
  expect(saved().providers.openai.model).toBe('original-model');
});

it('continues with the next write after a batch command fails', async () => {
  const failed = config.setMany([
    { key: 'provider', value: 'openai' },
    { key: 'providers.openai.model', value: 'fixture-failure' },
    { key: 'providers.openai.api_key', value: 'must-not-be-written' },
  ]);
  const rejection = expect(failed).rejects.toThrow('fixture config failure');
  await pauseFirst(rejection);
  const next = config.set('providers.openai.model', 'recovered-model');
  pending.push(next);
  writeFileSync(join(directory, 'release'), '');
  await Promise.all(pending);
  expect(saved().providers.openai).toEqual({ model: 'recovered-model', api_key: 'original-key' });
});

it('preserves unrelated configuration during a completed save and delete', async () => {
  writeFileSync(join(directory, 'release'), '');
  await config.setMany(buildOfficialSaveEntries('openai', 'saved-model', '', false));
  await config.deleteCustomProvider('fixture');
  expect(saved()).toEqual({
    provider: 'openai', providers: { openai: { model: 'saved-model', api_key: 'original-key' } },
    language: 'English',
  });
});
