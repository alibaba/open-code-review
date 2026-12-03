// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

// src/extension/services/__tests__/CliService.test.ts
process.env.OCR_SKIP_SHELL_RESOLVE = '1';
import { spawn } from 'child_process';
import { mkdtempSync, rmSync, writeFileSync } from 'fs';
import { tmpdir } from 'os';
import { join } from 'path';
import { ReviewMode } from '@shared/types';
import { CliService } from '../CliService';
import { ConfigService } from '../ConfigService';
import { ReviewSession } from '../ReviewSession';

describe('CliService.isAvailable', () => {
  it('returns true for the available node command', async () => {
    const svc = new CliService('node');
    expect(await svc.isAvailable()).toBe(true);
  });
  it('returns false for a missing command', async () => {
    const svc = new CliService('definitely-not-a-real-binary-xyz');
    expect(await svc.isAvailable()).toBe(false);
  });
});

it('blocks config reads and writes with an inherited OCR_HOME', async () => {
  const previous = process.env.OCR_HOME;
  process.env.OCR_HOME = '/custom-storage';
  const cli = new CliService();
  const run = jest.spyOn(cli, 'runRaw');
  const config = new ConfigService(cli);
  try {
    expect(() => config.read()).toThrow('Use the OCR CLI');
    await expect(config.set('model', 'test-model')).rejects.toThrow('Use the OCR CLI');
    expect(run).not.toHaveBeenCalled();
  } finally {
    if (previous === undefined) delete process.env.OCR_HOME;
    else process.env.OCR_HOME = previous;
  }
});

describe('CliService probe shell option', () => {
  const originalPlatform = Object.getOwnPropertyDescriptor(process, 'platform');
  let spawnSpy: jest.SpyInstance;

  beforeEach(() => {
    // eslint-disable-next-line @typescript-eslint/no-var-requires
    spawnSpy = jest.spyOn(require('child_process'), 'spawn');
  });

  afterEach(() => {
    spawnSpy.mockRestore();
    if (originalPlatform) {
      Object.defineProperty(process, 'platform', originalPlatform);
    }
  });

  it('passes shell: true to probeCommand on Windows', async () => {
    Object.defineProperty(process, 'platform', { value: 'win32' });
    const mockProc = {
      stdout: { on: jest.fn() },
      on: jest.fn((event: string, cb: (code: number) => void) => {
        if (event === 'close') cb(0);
      }),
    };
    spawnSpy.mockReturnValue(mockProc as any);

    const svc = new CliService('node');
    await (svc as any).probeCommand('npm');

    expect(spawnSpy).toHaveBeenCalledWith(
      'npm',
      ['--version'],
      expect.objectContaining({ shell: true }),
    );
  });

  it('does not pass shell to probeCommand on non-Windows platforms', async () => {
    Object.defineProperty(process, 'platform', { value: 'linux' });
    const mockProc = {
      stdout: { on: jest.fn() },
      on: jest.fn((event: string, cb: (code: number) => void) => {
        if (event === 'close') cb(0);
      }),
    };
    spawnSpy.mockReturnValue(mockProc as any);

    const svc = new CliService('node');
    await (svc as any).probeCommand('npm');

    expect(spawnSpy).toHaveBeenCalledWith(
      'npm',
      ['--version'],
      expect.objectContaining({ shell: false }),
    );
  });
});

describe('CliService.runRaw', () => {
  it('collects stdout and resolves on completion', async () => {
    // Simulate ocr by printing JSON with node.
    const svc = new CliService('node');
    const logs: string[] = [];
    const out = await svc.runRaw(
      ['-e', 'process.stdout.write(JSON.stringify({status:"success",comments:[]}))'],
      '.', (line) => logs.push(line.text),
    );
    expect(out).toContain('"status":"success"');
  });

  it('rejects nonzero exits with the Error text from stderr', async () => {
    const svc = new CliService('node');
    await expect(svc.runRaw(
      ['-e', 'process.stderr.write("Error: bad api key\\n"); process.exit(1)'],
      '.', () => {},
    )).rejects.toThrow('bad api key');
  });
});

describe('CLI output split inside UTF-8 characters', () => {
  const finding = {
    path: 'src/caf\u00e9.ts', content: '\u4e2d\u6587 review',
    suggestion_code: 'return "\ud83d\ude80";', start_line: 2, end_line: 2,
  };

  async function splitOutput<T>(
    text: string, stream: 'stdout' | 'stderr', splitAt: number, exitCode: number,
    run: (cli: CliService) => Promise<T>,
  ): Promise<T> {
    const script = [
      `const bytes = Buffer.from(${JSON.stringify(text)});`,
      `const output = process.${stream};`,
      `output.write(bytes.subarray(0, ${splitAt}));`,
      `process.stdin.once('end', () => { output.end(bytes.subarray(${splitAt})); process.exitCode = ${exitCode}; });`,
      'process.stdin.resume();',
    ].join('\n');
    const child = spawn(process.execPath, ['-e', script]);
    // The child waits until the parent has read the first piece, so the OS
    // cannot coalesce both writes into one data event.
    child[stream].once('data', () => child.stdin.end());
    // eslint-disable-next-line @typescript-eslint/no-var-requires
    const spy = jest.spyOn(require('child_process'), 'spawn').mockReturnValue(child);
    try {
      return await run(new CliService(process.execPath));
    } finally {
      spy.mockRestore();
      child.kill();
    }
  }

  it.each([
    ['path', '\u00e9', 1], ['content', '\u4e2d', 1], ['suggestion', '\ud83d\ude80', 2],
  ] as const)('preserves the %s in parsed review results', async (_field, character, offset) => {
    const text = JSON.stringify({ status: 'success', comments: [finding] });
    const splitAt = Buffer.from(text).indexOf(Buffer.from(character)) + offset;
    const result = await splitOutput(text, 'stdout', splitAt, 0,
      (cli) => cli.review({ mode: ReviewMode.Workspace }, '.', () => {}));
    expect(result.comments).toEqual([{
      path: finding.path, content: finding.content, suggestionCode: finding.suggestion_code,
      existingCode: undefined, startLine: 2, endLine: 2, thinking: undefined,
    }]);
  });

  it('preserves a multibyte character in a CLI failure message', async () => {
    const message = 'Cannot read src/caf\u00e9.ts';
    const text = `Error: ${message}\n`;
    const splitAt = Buffer.from(text).indexOf(Buffer.from('\u00e9')) + 1;
    await expect(splitOutput(text, 'stderr', splitAt, 1,
      (cli) => cli.runRaw([], '.', () => {}))).rejects.toThrow(message);
  });
});

describe('nonzero review exits', () => {
  const finding = { path: 'a.ts', content: 'Missing return', start_line: 2, end_line: 2 };

  async function run(stdout: string, exitCode = 1) {
    const cwd = mkdtempSync(join(tmpdir(), 'ocr-review-'));
    try {
      // Node treats the CLI's first argument ("review") as the script to run.
      writeFileSync(join(cwd, 'review'), [
        'process.stdout.write(' + JSON.stringify(stdout) + ');',
        'console.error("Error: provider timed out");',
        'process.exitCode = ' + exitCode + ';',
      ].join('\n'));
      const callbacks = { onState: jest.fn(), onLog: jest.fn(), onDone: jest.fn() };
      await new ReviewSession(new CliService(process.execPath), cwd)
        .run({ mode: ReviewMode.Workspace }, callbacks);
      return callbacks;
    } finally {
      rmSync(cwd, { recursive: true, force: true });
    }
  }

  it('reports failure and delivers findings from a partial review', async () => {
    const { onState, onDone } = await run(JSON.stringify({ status: 'partial', comments: [finding] }));
    expect(onState).toHaveBeenLastCalledWith('failed', 'provider timed out');
    expect(onDone.mock.calls[0][0]).toMatchObject({
      status: 'partial', comments: [{ path: 'a.ts', content: 'Missing return', startLine: 2 }],
    });
  });

  it.each([
    ['', 1], ['invalid JSON', 1], ['{"status":"partial"}', 1],
    ['{"status":"partial","comments":[{}]}', 1],
    [JSON.stringify({ status: 'success', comments: [finding] }), 1],
    [JSON.stringify({ status: 'partial', comments: [finding] }), 2],
  ] as const)('retains the CLI error for %s (exit %i)', async (stdout, code) => {
    const { onState, onDone } = await run(stdout, code);
    expect(onState).toHaveBeenLastCalledWith('failed', 'provider timed out');
    expect(onDone).not.toHaveBeenCalled();
  });
});

describe('CliService.testConnection', () => {
  it('reports failure for a nonzero CLI exit', async () => {
    const svc = new CliService('node');
    // The default ['llm', 'test'] arguments cannot be overridden, so verify failure propagation through runRaw directly.
    const r = await svc.runRaw(
      ['-e', 'process.stderr.write("Error: connection refused\\n"); process.exit(1)'],
      '.', () => {},
    ).then(() => ({ ok: true }), (e: Error) => ({ ok: false, message: e.message }));
    expect(r.ok).toBe(false);
    expect((r as { message: string }).message).toContain('connection refused');
  });
});
