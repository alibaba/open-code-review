// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { mkdtempSync, rmSync, writeFileSync } from 'fs';
import { tmpdir } from 'os';
import { join } from 'path';
import { CliService } from '../CliService';
import { getShellEnv, resolveBin } from '../shellEnv';

jest.mock('../shellEnv', () => ({ getShellEnv: jest.fn(), resolveBin: jest.fn() }));

describe('CLI availability independent of npm installation tools', () => {
  let directory: string;

  beforeEach(() => {
    directory = mkdtempSync(join(tmpdir(), 'ocr-environment-'));
    (getShellEnv as jest.Mock).mockReturnValue({ ...process.env, PATH: directory });
  });

  afterEach(() => rmSync(directory, { recursive: true, force: true }));

  it.each([
    [false, false, true],
    [true, false, true],
    [true, true, true],
    [true, true, false],
    [false, false, false],
  ])('probes OCR with node=%s npm=%s ocr=%s', async (node, npm, ocr) => {
    const paths = new Map<string, string>();
    for (const [name, available] of [['node', node], ['npm', npm], ['ocr', ocr]] as const) {
      const file = join(directory, name + (process.platform === 'win32' ? '.cmd' : ''));
      if (available) {
        const script = process.platform === 'win32'
          ? '@echo off\r\necho v1.0.0\r\n'
          : '#!/bin/sh\nprintf "v1.0.0\\n"\n';
        writeFileSync(file, script, { mode: 0o755 });
      }
      paths.set(name, file);
    }
    (resolveBin as jest.Mock).mockImplementation((name: string) => paths.get(name));

    const service = new CliService();
    const env = await service.checkEnvironment();

    expect(env.node.ok).toBe(node);
    expect(env.npm.ok).toBe(node && npm);
    expect(env.ocr.ok).toBe(ocr);
    expect(await service.isAvailable()).toBe(ocr);
    if (ocr) expect(env.ocr.version).toBe('v1.0.0');
  });
});
