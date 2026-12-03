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

  // Quotes and tabs are legal filename characters on POSIX, but not Windows.
  (process.platform === 'win32' ? it.skip : it).each([
    'untracked', 'workspace', 'commit', 'branch',
  ])('preserves Unicode in C-quoted paths for %s reviews', async (mode) => {
    const paths = ['na\u00efve "file".ts', '\u4e2d\u6587\tfile.ts', 'emoji \u{1f600}"file.ts', 'ascii "file".ts'];
    const git = async (...args: string[]) => (await execFileAsync('git', args, { cwd: repoRoot })).stdout;
    await git('config', 'user.email', 'test@example.com');
    await git('config', 'user.name', 'Test User');
    await git('config', 'commit.gpgsign', 'false');
    await writeFile(path.join(repoRoot, 'base.ts'), 'export const base = true;\n');
    if (mode === 'workspace') {
      for (const name of paths) await writeFile(path.join(repoRoot, name), 'export const value = 1;\n');
    }
    await git('add', '.');
    await git('commit', '-q', '-m', 'base');
    await git('branch', '-M', 'main');
    if (mode === 'branch') await git('checkout', '-q', '-b', 'feature');
    for (const name of paths) await writeFile(path.join(repoRoot, name), 'export const value = 2;\n');

    const service = new GitService();
    let files;
    if (mode === 'commit' || mode === 'branch') {
      await git('add', '.');
      await git('commit', '-q', '-m', 'change');
      files = mode === 'commit'
        ? await service.getCommitFiles((await git('rev-parse', 'HEAD')).trim())
        : await service.getBranchDiff('main', 'feature');
    } else {
      files = (await service.getState(ReviewMode.Workspace)).workspaceFiles;
    }

    expect(files.map((file) => file.path).sort()).toEqual([...paths].sort());
    for (const file of files) {
      expect(await readFile(path.join(repoRoot, file.path), 'utf8')).toBe('export const value = 2;\n');
    }
  });
});
