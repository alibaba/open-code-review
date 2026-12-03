// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import * as vscode from 'vscode';
import { execFileSync } from 'child_process';
import { mkdtempSync, rmSync, writeFileSync } from 'fs';
import { tmpdir } from 'os';
import { join } from 'path';
import { WebviewToHost } from '@shared/messages';
import { FileChange, ReviewMode } from '@shared/types';
import { SidebarProvider } from '../SidebarProvider';
import { CommentProvider } from '../CommentProvider';
import { CliService } from '../../services/CliService';
import { ConfigService } from '../../services/ConfigService';
import { GitService } from '../../services/GitService';

jest.mock('vscode');

function barrier() {
  let release!: () => void;
  const promise = new Promise<void>((resolve) => { release = resolve; });
  return { promise, release };
}

it.each([ReviewMode.Commit, ReviewMode.Branch])('correlates real Git %s results that finish out of order', async (mode) => {
  const directory = mkdtempSync(join(tmpdir(), 'ocr-preview-'));
  const git = (...args: string[]) => execFileSync('git', args, { cwd: directory, encoding: 'utf8' }).trim();
  try {
    git('init', '--quiet');
    git('config', 'user.name', 'OCR Test');
    git('config', 'user.email', 'ocr-test@example.com');
    git('config', 'commit.gpgsign', 'false');
    writeFileSync(join(directory, 'file.ts'), 'const value = 1;\n');
    git('add', '.');
    git('commit', '--quiet', '-m', 'initial');
    const base = git('rev-parse', 'HEAD');
    git('commit', '--allow-empty', '--quiet', '-m', 'no changes');
    const empty = git('rev-parse', 'HEAD');
    writeFileSync(join(directory, 'file.ts'), 'const value = 2;\n');
    git('commit', '--all', '--quiet', '-m', 'change source');
    const changed = git('rev-parse', 'HEAD');
    const api = { repositories: [{ rootUri: vscode.Uri.file(directory) }] };
    jest.spyOn(vscode.extensions, 'getExtension').mockReturnValue({ isActive: true, exports: { getAPI: () => api } } as vscode.Extension<any>);
    Object.assign(vscode.workspace, { workspaceFolders: [{ uri: vscode.Uri.file(directory) }] });
    const service = new GitService();
    jest.spyOn(service, 'watchWorkspaceChanges').mockReturnValue({ dispose: jest.fn() });
    const firstReady = barrier();
    const secondReady = barrier();
    const firstRelease = barrier();
    const secondRelease = barrier();
    const originalCommit = service.getCommitFiles.bind(service);
    const originalBranch = service.getBranchDiff.bind(service);
    const delayed = async (files: FileChange[], ref: string): Promise<FileChange[]> => {
      (ref === empty ? firstReady : secondReady).release();
      await (ref === empty ? firstRelease : secondRelease).promise;
      return files;
    };
    jest.spyOn(service, 'getCommitFiles').mockImplementation(async (ref) => delayed(await originalCommit(ref), ref));
    jest.spyOn(service, 'getBranchDiff').mockImplementation(async (from, to) => delayed(await originalBranch(from, to), to));
    let receive!: (message: WebviewToHost) => Promise<void>;
    const postMessage = jest.fn();
    const view = {
      webview: {
        postMessage, asWebviewUri: () => 'script.js', cspSource: 'test',
        onDidReceiveMessage: (handler: typeof receive) => { receive = handler; return { dispose: jest.fn() }; },
      },
      onDidDispose: jest.fn(),
    };
    const provider = new SidebarProvider({} as vscode.Uri, {} as CliService, {} as ConfigService, service, { onSync: jest.fn() } as unknown as CommentProvider);
    provider.resolveWebviewView(view as unknown as vscode.WebviewView);
    const request = (ref: string, requestId?: string): WebviewToHost => ({
      type: 'getModeFiles', mode, from: base, to: ref, commit: ref, requestId,
    } as WebviewToHost);
    const first = receive(request(empty, 'empty-comparison'));
    const second = receive(request(changed, 'changed-comparison'));
    await Promise.all([firstReady.promise, secondReady.promise]);
    secondRelease.release();
    await second;
    firstRelease.release();
    await first;
    expect(postMessage.mock.calls.map(([message]) => message)).toEqual([
      { type: 'modeFiles', mode, requestId: 'changed-comparison', files: [{ path: 'file.ts', status: 'modified' }] },
      { type: 'modeFiles', mode, requestId: 'empty-comparison', files: [] },
    ]);

    await receive(request('missing-reference-for-test', 'failed-comparison'));
    expect(postMessage).toHaveBeenLastCalledWith({ type: 'modeFiles', mode, requestId: 'failed-comparison', files: [] });
    await receive(request(changed));
    expect(postMessage).toHaveBeenLastCalledWith({
      type: 'modeFiles', mode, requestId: undefined, files: [{ path: 'file.ts', status: 'modified' }],
    });
    const gitState = { branches: [], currentBranch: '', recentCommits: [], workspaceFiles: [] };
    jest.spyOn(service, 'getState').mockResolvedValue(gitState);
    await receive({ type: 'getGitState', mode: ReviewMode.Workspace, requestId: 'workspace-refresh' });
    expect(postMessage).toHaveBeenLastCalledWith({ type: 'gitState', gitState, requestId: 'workspace-refresh' });
  } finally {
    jest.restoreAllMocks();
    rmSync(directory, { recursive: true, force: true });
  }
});
