// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import * as vscode from 'vscode';
import { CliResult, FileChange, ReviewComment, ReviewMode } from '@shared/types';
import { CliService } from '../../services/CliService';
import { ConfigService } from '../../services/ConfigService';
import { GitService } from '../../services/GitService';
import { CommentProvider } from '../CommentProvider';
import { SidebarProvider } from '../SidebarProvider';

jest.mock('vscode', () => ({
  ...jest.requireActual('../../../../__mocks__/vscode'),
  comments: { createCommentController: jest.fn() },
}));

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason: Error) => void;
  const promise = new Promise<T>((res, rej) => { resolve = res; reject = rej; });
  return { promise, resolve, reject };
}

const comment = (path: string): ReviewComment => ({
  path, startLine: 1, endLine: 1, content: path,
});

afterEach(() => jest.restoreAllMocks());

it.each(['prepare', 'anchor', 'document', 'document rejection'])(
  'does not mount or synchronize an old review after %s finishes', async (stage) => {
    const entered = deferred<void>();
    const release = deferred<any>();
    const createCommentThread = jest.fn((_uri, _range, comments) => ({ comments, dispose: jest.fn() }));
    (vscode.comments.createCommentController as jest.Mock).mockReturnValue({
      createCommentThread, dispose: jest.fn(),
    });
    const showTextDocument = jest.fn().mockResolvedValue(undefined);
    Object.assign(vscode.window, { showTextDocument });

    const git = new GitService();
    jest.spyOn(git, 'getCommitFiles').mockImplementation(async () => {
      entered.resolve();
      return release.promise;
    });
    jest.spyOn(git, 'readWorkspaceFile').mockImplementation(async (path) => {
      if (stage === 'anchor' && path === 'old.ts') {
        entered.resolve();
        return release.promise;
      }
      return 'source\n';
    });
    jest.spyOn(vscode.workspace, 'openTextDocument').mockImplementation(async (uri: any) => {
      if (stage.startsWith('document') && uri.fsPath.endsWith('/old.ts')) {
        entered.resolve();
        return release.promise;
      }
      return {} as vscode.TextDocument;
    });
    const provider = new CommentProvider(vscode.Uri.file('/extension'), git);
    const sync = jest.fn();
    provider.onSync(sync);
    const oldShow = provider.show([comment('old.ts')], stage === 'prepare'
      ? { mode: ReviewMode.Commit, commit: 'old-commit' }
      : { mode: ReviewMode.Workspace });
    await entered.promise;

    // The replacement can finish before an old Git or document operation returns.
    await provider.show([comment('new.ts')], { mode: ReviewMode.Workspace });
    expect(createCommentThread).toHaveBeenCalledTimes(1);
    const activeThread = createCommentThread.mock.results[0].value;
    sync.mockClear();
    showTextDocument.mockClear();
    if (stage === 'document rejection') release.reject(new Error('old document closed'));
    else release.resolve(stage === 'prepare' ? [] : stage === 'anchor' ? 'source\n' : {});
    await oldShow;

    expect(createCommentThread).toHaveBeenCalledTimes(1);
    expect(provider.indexOfThread(activeThread as any)).toBe(0);
    expect(activeThread.dispose).not.toHaveBeenCalled();
    expect(sync).not.toHaveBeenCalled();
    expect(showTextDocument).not.toHaveBeenCalled();
    provider.dispose();
  },
);

it('does not synchronize a cleared review after its first editor opens', async () => {
  const entered = deferred<void>();
  const release = deferred<void>();
  const thread = { comments: [], dispose: jest.fn() };
  (vscode.comments.createCommentController as jest.Mock).mockReturnValue({
    createCommentThread: jest.fn().mockReturnValue(thread), dispose: jest.fn(),
  });
  Object.assign(vscode.window, { showTextDocument: jest.fn(async () => {
    entered.resolve();
    await release.promise;
  }) });
  const git = new GitService();
  jest.spyOn(git, 'readWorkspaceFile').mockResolvedValue('source\n');
  const provider = new CommentProvider(vscode.Uri.file('/extension'), git);
  const sync = jest.fn();
  provider.onSync(sync);
  const showing = provider.show([comment('old.ts')], { mode: ReviewMode.Workspace });
  await entered.promise;
  provider.clear();
  release.resolve();
  await showing;
  expect(thread.dispose).toHaveBeenCalledTimes(1);
  expect(sync).not.toHaveBeenCalled();
  provider.dispose();
});

it('keeps current Git file statuses when an earlier preparation finishes late', async () => {
  const release = deferred<FileChange[]>();
  const git = new GitService();
  jest.spyOn(git, 'getCommitFiles')
    .mockReturnValueOnce(release.promise)
    .mockResolvedValueOnce([{ path: 'source.ts', status: 'modified' }]);
  const oldPrepare = git.prepareReviewFileStatus({ mode: ReviewMode.Commit, commit: 'old' });
  await git.prepareReviewFileStatus({ mode: ReviewMode.Commit, commit: 'new' });
  release.resolve([{ path: 'source.ts', status: 'deleted' }]);
  await oldPrepare;
  expect(await git.getReviewFileStatus('source.ts')).toBe('modified');
});

it('invalidates pending comment mounting when the sidebar starts another review', async () => {
  const documentEntered = deferred<void>();
  const documentRelease = deferred<vscode.TextDocument>();
  const replacement = deferred<CliResult>();
  const createCommentThread = jest.fn();
  (vscode.comments.createCommentController as jest.Mock).mockReturnValue({
    createCommentThread, dispose: jest.fn(),
  });
  jest.spyOn(vscode.workspace, 'openTextDocument').mockImplementation(() => {
    documentEntered.resolve();
    return documentRelease.promise;
  });
  const git = new GitService();
  jest.spyOn(git, 'readWorkspaceFile').mockResolvedValue('source\n');
  const comments = new CommentProvider(vscode.Uri.file('/extension'), git);
  const showing = jest.spyOn(comments, 'show');
  const oldResult: CliResult = { status: 'success', comments: [comment('old.ts')] };
  const cli = { review: jest.fn().mockResolvedValueOnce(oldResult).mockReturnValueOnce(replacement.promise) };
  const sidebar = new SidebarProvider(
    vscode.Uri.file('/extension'), cli as unknown as CliService,
    {} as ConfigService, git, comments,
  );
  const postMessage = jest.fn();
  (sidebar as any).view = { webview: { postMessage } };
  const start = () => (sidebar as any).handle({ type: 'startReview', options: { mode: ReviewMode.Workspace } });
  await start();
  await documentEntered.promise;
  const newRun = start();
  postMessage.mockClear();
  documentRelease.resolve({} as vscode.TextDocument);
  await showing.mock.results[0].value;
  expect(createCommentThread).not.toHaveBeenCalled();
  expect(postMessage).not.toHaveBeenCalled();

  const newResult: CliResult = { status: 'success', comments: [] };
  replacement.resolve(newResult);
  await newRun;
  expect(postMessage).toHaveBeenLastCalledWith({ type: 'reviewDone', result: newResult });
  comments.dispose();
});
