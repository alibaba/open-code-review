// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { execFile } from 'child_process';
import { mkdtemp, readFile, rm, writeFile } from 'fs/promises';
import { tmpdir } from 'os';
import path from 'path';
import { promisify } from 'util';
import * as vscode from 'vscode';
import { ReviewMode } from '@shared/types';
import { GitService } from '../GitService';
import { buildWorkspaceFiles } from '../gitMap';

const execFileAsync = promisify(execFile);

describe('GitService workspace files', () => {
  let repoRoot: string;
  const originalWorkspaceFolders = vscode.workspace.workspaceFolders;

  beforeEach(async () => {
    repoRoot = await mkdtemp(path.join(tmpdir(), 'ocr-vscode-git-'));
    await execFileAsync('git', ['init', '-q'], { cwd: repoRoot });
    (vscode.workspace as any).workspaceFolders = [{ uri: { fsPath: repoRoot } }];
  });

  afterEach(async () => {
    (vscode.workspace as any).workspaceFolders = originalWorkspaceFolders;
    await rm(repoRoot, { recursive: true, force: true });
  });

  it('includes staged and untracked files before the first commit', async () => {
    await writeFile(path.join(repoRoot, 'staged.ts'), 'export const staged = true;\n');
    await execFileAsync('git', ['add', 'staged.ts'], { cwd: repoRoot });
    await writeFile(path.join(repoRoot, 'untracked.ts'), 'export const untracked = true;\n');

    const state = await new GitService().getState(ReviewMode.Workspace);

    expect(state.workspaceFiles).toEqual([
      { path: 'staged.ts', status: 'added' },
      { path: 'untracked.ts', status: 'added' },
    ]);
  });

  (process.platform === 'win32' ? it.skip : it)('keeps untracked filenames distinct from their trimmed neighbors', async () => {
    const names = [' leading.ts', 'leading.ts', 'trailing.ts ', 'trailing.ts', '   ', 'plain.ts'];
    for (const name of names) await writeFile(path.join(repoRoot, name), `contents of ${name}`);

    const state = await new GitService().getState(ReviewMode.Workspace);

    expect(state.workspaceFiles.map(file => file.path).sort()).toEqual([...names].sort());
    for (const file of state.workspaceFiles) {
      expect(await readFile(path.join(repoRoot, file.path), 'utf8')).toBe(`contents of ${file.path}`);
    }
  });

  (process.platform === 'win32' ? it.skip : it).each([undefined, 'true', 'false'])('keeps exact untracked paths with core.quotepath=%s', async quotePath => {
    const names = [' leading.ts', 'trailing.ts ', '   ', 'tab\tname.ts', 'line\nname.ts', 'carriage\rname.ts', '\u4e2d.ts', 'plain.ts'];
    for (const name of names) await writeFile(path.join(repoRoot, name), name);
    const args = quotePath === undefined ? [] : ['-c', `core.quotepath=${quotePath}`];
    const { stdout } = await execFileAsync('git', [...args, 'ls-files', '--others', '--exclude-standard'], { cwd: repoRoot });

    const files = buildWorkspaceFiles('', '', stdout);

    expect(files.map(file => file.path).sort()).toEqual([...names].sort());
    for (const file of files) expect(await readFile(path.join(repoRoot, file.path), 'utf8')).toBe(file.path);
  });

  it('lists merge commit files relative to the first parent', async () => {
    await execFileAsync('git', ['config', 'user.email', 'test@example.com'], { cwd: repoRoot });
    await execFileAsync('git', ['config', 'user.name', 'Test User'], { cwd: repoRoot });

    await writeFile(path.join(repoRoot, 'base.ts'), 'export const base = true;\n');
    await execFileAsync('git', ['add', 'base.ts'], { cwd: repoRoot });
    await execFileAsync('git', ['commit', '-q', '-m', 'base'], { cwd: repoRoot });
    await execFileAsync('git', ['branch', '-M', 'main'], { cwd: repoRoot });

    await execFileAsync('git', ['checkout', '-q', '-b', 'feature'], { cwd: repoRoot });
    await writeFile(path.join(repoRoot, 'feature.ts'), 'export const feature = true;\n');
    await execFileAsync('git', ['add', 'feature.ts'], { cwd: repoRoot });
    await execFileAsync('git', ['commit', '-q', '-m', 'feature'], { cwd: repoRoot });

    await execFileAsync('git', ['checkout', '-q', 'main'], { cwd: repoRoot });
    await writeFile(path.join(repoRoot, 'main.ts'), 'export const main = true;\n');
    await execFileAsync('git', ['add', 'main.ts'], { cwd: repoRoot });
    await execFileAsync('git', ['commit', '-q', '-m', 'main'], { cwd: repoRoot });
    await execFileAsync('git', ['merge', '--no-ff', '-q', 'feature', '-m', 'merge'], { cwd: repoRoot });

    const mergeSha = (await execFileAsync('git', ['rev-parse', 'HEAD'], { cwd: repoRoot })).stdout.trim();
    const files = await new GitService().getCommitFiles(mergeSha);

    expect(files).toEqual([{ path: 'feature.ts', status: 'added' }]);
  });
});
