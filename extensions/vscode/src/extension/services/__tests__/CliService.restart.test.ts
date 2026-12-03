// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

process.env.OCR_SKIP_SHELL_RESOLVE = '1';
import { ChildProcessWithoutNullStreams } from 'child_process';
import { once } from 'events';
import { CliService } from '../CliService';

const posixTest = process.platform === 'win32' ? it.skip : it;

posixTest('keeps a restarted review cancellable when the old process closes later', async () => {
  // eslint-disable-next-line @typescript-eslint/no-var-requires
  const spawnSpy = jest.spyOn(require('child_process'), 'spawn');
  const children: ChildProcessWithoutNullStreams[] = [];
  const cli = new CliService(process.execPath);
  const script = [
    "process.on('SIGTERM', () => process.stderr.write('stopping\\n'));",
    "process.stdin.once('end', () => process.exit(0));",
    'process.stdin.resume();',
    "process.stderr.write('ready\\n');",
  ].join('\n');

  try {
    const oldRun = cli.runRaw(['-e', script], '.', () => {});
    const oldChild = spawnSpy.mock.results[0].value as ChildProcessWithoutNullStreams;
    children.push(oldChild);
    await once(oldChild.stderr, 'data');
    cli.cancel();

    const newRun = cli.runRaw(['-e', script], '.', () => {});
    const newChild = spawnSpy.mock.results[1].value as ChildProcessWithoutNullStreams;
    children.push(newChild);
    await once(newChild.stderr, 'data');
    // Let the cancelled process finish only after its replacement is running.
    oldChild.stdin.end();
    await oldRun;

    cli.cancel();
    const signalled = newChild.killed;
    newChild.stdin.end();
    await newRun;
    expect(signalled).toBe(true);
  } finally {
    for (const child of children) child.kill('SIGKILL');
    spawnSpy.mockRestore();
  }
});
