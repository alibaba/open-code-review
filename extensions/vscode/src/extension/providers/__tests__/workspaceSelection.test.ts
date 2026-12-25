// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { execFile } from 'child_process';
import { mkdir, mkdtemp, realpath, rm, writeFile } from 'fs/promises';
import { tmpdir } from 'os';
import path from 'path';
import { promisify } from 'util';
import * as vscode from 'vscode';
import { COMMANDS, SIDEBAR_VIEW_ID } from '@shared/constants';
import { HostToWebview, WebviewToHost } from '@shared/messages';
import { FileChange, ReviewMode } from '@shared/types';
import { initialState, reducer } from '../../../../../frontend/src/webview/store';
import { activate, deactivate } from '../../extension';
import { GitService } from '../../services/GitService';
import { CommentProvider } from '../CommentProvider';
import { SidebarProvider } from '../SidebarProvider';

const execFileAsync = promisify(execFile);
const result = { status: 'success', comments: [], warnings: [] };
const suggestion = {
  path: 'shared.ts', content: 'Use the corrected value.', suggestionCode: 'corrected', startLine: 1, endLine: 1,
};

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((done) => { resolve = done; });
  return { promise, resolve };
}

describe('workspace selection', () => {
  let temp: string;
  let first: vscode.WorkspaceFolder;
  let second: vscode.WorkspaceFolder;
  const originalFolders = vscode.workspace.workspaceFolders;

  beforeEach(async () => {
    temp = await realpath(await mkdtemp(path.join(tmpdir(), 'ocr-workspaces-')));
    first = { name: 'first', index: 0, uri: vscode.Uri.file(path.join(temp, 'first')) };
    second = { name: 'second', index: 1, uri: vscode.Uri.file(path.join(temp, 'second')) };
    for (const folder of [first, second]) {
      await mkdir(folder.uri.fsPath);
      await execFileAsync('git', ['init', '-q'], { cwd: folder.uri.fsPath });
      await writeFile(path.join(folder.uri.fsPath, 'shared.ts'), `${folder.name} project\n`);
    }
    (vscode.workspace as any).workspaceFolders = [first, second];
    jest.spyOn(vscode.window, 'showWorkspaceFolderPick').mockResolvedValue(second);
  });

  afterEach(async () => {
    jest.restoreAllMocks();
    (vscode.workspace as any).workspaceFolders = originalFolders;
    await rm(temp, { recursive: true, force: true });
  });

  function sidebar(git = new GitService(), commentProvider?: CommentProvider) {
    const cli = { review: jest.fn().mockResolvedValue(result), cancel: jest.fn() };
    const comments = { onSync: jest.fn(), show: jest.fn(), clear: jest.fn() };
    const posts: HostToWebview[] = [];
    const watch = jest.spyOn(GitService.prototype, 'watchWorkspaceChanges')
      .mockImplementation(() => ({ dispose: jest.fn() }));
    let handle!: (message: WebviewToHost) => Promise<void>;
    let close!: () => void;
    const provider = new SidebarProvider(first.uri, cli as any, { read: () => null } as any, git, (commentProvider ?? comments) as any);
    provider.resolveWebviewView({
      webview: {
        asWebviewUri: (uri: vscode.Uri) => uri,
        onDidReceiveMessage: (callback: typeof handle) => { handle = callback; },
        postMessage: (message: HostToWebview) => { posts.push(message); },
      },
      onDidDispose: (listener: () => void) => { close = listener; },
    } as any);
    return { handle, cli, comments, posts, watch, close };
  }

  it('registers the sidebar and keeps its configuration panel connected after activation', async () => {
    const register = jest.spyOn(vscode.window, 'registerWebviewViewProvider');
    const commands = jest.spyOn(vscode.commands, 'registerCommand');
    const panels = jest.spyOn(vscode.window, 'createWebviewPanel');
    try {
      activate({ extensionUri: first.uri, subscriptions: [] } as unknown as vscode.ExtensionContext);
      expect(register).toHaveBeenCalledWith(SIDEBAR_VIEW_ID, expect.any(SidebarProvider), expect.anything());
      const open = commands.mock.calls.find(([id]) => id === COMMANDS.configOpen)?.[1];
      expect(open).toBeDefined();
      open!();
      const panel = panels.mock.results[0].value as vscode.WebviewPanel;
      const post = jest.spyOn(panel.webview, 'postMessage');
      const copy = jest.spyOn(vscode.env.clipboard, 'writeText');
      const receive = jest.mocked(panel.webview.onDidReceiveMessage).mock.calls[0][0];
      receive({ type: 'copyToClipboard', text: 'project config' });
      await new Promise((resolve) => setImmediate(resolve));
      expect(copy).toHaveBeenCalledWith('project config');
      expect(post).toHaveBeenCalledWith({ type: 'copyDone' });
    } finally {
      deactivate();
    }
  });

  it('runs the CLI from the selected Git root when the workspace is a subdirectory', async () => {
    const nested = { ...second, uri: vscode.Uri.file(path.join(second.uri.fsPath, 'src')) };
    await mkdir(nested.uri.fsPath);
    const { handle, cli } = sidebar(new GitService(undefined, nested));

    await handle({ type: 'startReview', options: { mode: ReviewMode.Workspace } });

    expect(cli.review.mock.calls[0][1]).toBe(second.uri.fsPath);
  });

  it('switches the file list and watcher without publishing an old project response', async () => {
    const git = new GitService();
    const oldState = await git.getState(ReviewMode.Workspace);
    const pending = deferred<typeof oldState>();
    jest.spyOn(git, 'getState').mockReturnValue(pending.promise);
    const { handle, posts, comments, watch } = sidebar(git);
    const stale = handle({ type: 'getGitState', mode: ReviewMode.Workspace });

    await handle({ type: 'selectWorkspace' });
    pending.resolve(oldState);
    await stale;

    expect(posts).toHaveLength(1);
    expect(posts[0]).toMatchObject({
      type: 'workspaceChanged',
      gitState: { workspaceFolder: { path: second.uri.fsPath }, workspaceFiles: [{ path: 'shared.ts', status: 'added' }] },
    });
    expect(comments.clear).toHaveBeenCalled();
    expect(watch.mock.results[0].value.dispose).toHaveBeenCalled();
    expect(watch).toHaveBeenCalledTimes(2);
  });

  it('does not attach a watcher if the sidebar closes during a folder pick', async () => {
    const { handle, close, watch, posts } = sidebar();
    const pick = deferred<vscode.WorkspaceFolder>();
    jest.mocked(vscode.window.showWorkspaceFolderPick).mockReturnValueOnce(pick.promise);
    const switching = handle({ type: 'selectWorkspace' });
    close();
    pick.resolve(second);
    await switching;
    expect(watch).toHaveBeenCalledTimes(1);
    expect(watch.mock.results[0].value.dispose).toHaveBeenCalledTimes(1);
    expect(posts).toEqual([]);
  });

  it('does not open a pending file diff over the newly selected project', async () => {
    const git = new GitService();
    const { handle } = sidebar(git);
    const started = deferred<void>();
    const root = deferred<string>();
    jest.spyOn(git, 'getRepositoryRoot').mockImplementationOnce(() => {
      started.resolve();
      return root.promise;
    });
    jest.spyOn(vscode.extensions, 'getExtension').mockReturnValue({
      isActive: true, exports: { getAPI: () => ({ toGitUri: (uri: vscode.Uri) => uri }) },
    } as any);
    const open = jest.spyOn(vscode.commands, 'executeCommand');
    const loading = handle({ type: 'openFileDiff', path: 'shared.ts', status: 'modified', mode: ReviewMode.Workspace });
    await started.promise;
    await handle({ type: 'selectWorkspace' });
    root.resolve(first.uri.fsPath);
    await loading;
    expect(open).not.toHaveBeenCalled();
  });

  it('does not replace a failed native diff with an old patch after switching folders', async () => {
    const { handle } = sidebar();
    jest.spyOn(vscode.extensions, 'getExtension').mockReturnValue({
      isActive: true, exports: { getAPI: () => ({ toGitUri: (uri: vscode.Uri) => uri }) },
    } as any);
    const started = deferred<void>();
    const fallback = deferred<void>();
    jest.spyOn(vscode.commands, 'executeCommand').mockImplementationOnce(async () => {
      started.resolve();
      await fallback.promise;
      throw new Error('Diff editor unavailable');
    });
    const reveal = jest.spyOn(vscode.window, 'showTextDocument');
    const loading = handle({
      type: 'openFileDiff', path: 'shared.ts', status: 'modified', mode: ReviewMode.Commit, commit: 'HEAD',
    });
    await started.promise;
    await handle({ type: 'selectWorkspace' });
    fallback.resolve();
    await loading;
    expect(reveal).not.toHaveBeenCalled();
  });

  it('respects the last choice when the user reselects the original folder while another loads', async () => {
    const git = new GitService();
    const selected = git.forWorkspace(second);
    const state = await selected.getState(ReviewMode.Workspace);
    const pending = deferred<typeof state>();
    const loading = deferred<void>();
    jest.spyOn(git, 'forWorkspace').mockReturnValue(selected);
    jest.spyOn(selected, 'getState').mockImplementation(() => { loading.resolve(); return pending.promise; });
    const { handle, posts } = sidebar(git);
    const switching = handle({ type: 'selectWorkspace' });
    await loading.promise;
    jest.mocked(vscode.window.showWorkspaceFolderPick).mockResolvedValueOnce(first);
    await handle({ type: 'selectWorkspace' });
    pending.resolve(state);
    await switching;
    expect(posts).toEqual([]);
  });

  it('keeps the selected project through review completion and comment mounting', async () => {
    const git = new GitService(undefined, second);
    const { handle, cli, comments, posts } = sidebar(git);
    const review = deferred<any>();
    const mounting = deferred<void>();
    cli.review.mockReturnValue(review.promise);
    const shown = deferred<void>();
    comments.show.mockImplementation(() => { shown.resolve(); return mounting.promise; });
    const running = handle({ type: 'startReview', options: { mode: ReviewMode.Workspace } });
    await handle({ type: 'selectWorkspace' });
    expect(vscode.window.showWorkspaceFolderPick).not.toHaveBeenCalled();

    review.resolve({ ...result, comments: [{ path: 'shared.ts', content: 'comment', startLine: 1, endLine: 1 }] });
    await shown.promise;
    await handle({ type: 'selectWorkspace' });
    expect(vscode.window.showWorkspaceFolderPick).not.toHaveBeenCalled();
    expect(comments.show.mock.calls[0][2]).toBe(git);
    expect(posts.reduce(reducer, initialState).view).toBe('running');
    mounting.resolve();
    await running;
    expect(posts.reduce(reducer, initialState).view).toBe('done');
  });

  it('ignores late CLI output after cancellation and a workspace switch', async () => {
    const { handle, cli, posts } = sidebar();
    const started = deferred<void>();
    const pending = deferred<typeof result>();
    cli.review.mockImplementation(() => { started.resolve(); return pending.promise; });
    const running = handle({ type: 'startReview', options: { mode: ReviewMode.Workspace } });
    await started.promise;
    await handle({ type: 'cancelReview' });
    expect(cli.cancel).toHaveBeenCalledTimes(1);
    await handle({ type: 'selectWorkspace' });
    cli.review.mock.calls[0][2]({ level: 'info', text: 'late log' });
    pending.resolve(result);
    await running;
    expect(posts.map((msg) => msg.type)).toEqual(['stateChange', 'stateChange', 'workspaceChanged']);
    expect(posts[1]).toMatchObject({ state: 'cancelled' });
  });

  it('drops pending comment mounts and results when the review is cancelled', async () => {
    const git = new GitService();
    const comments = new CommentProvider();
    const { handle, cli, posts } = sidebar(git, comments);
    cli.review.mockResolvedValue({ ...result, comments: [suggestion] });
    const opening = deferred<void>();
    const pending = deferred<vscode.TextDocument>();
    jest.spyOn(vscode.workspace, 'openTextDocument').mockImplementationOnce(() => {
      opening.resolve();
      return pending.promise;
    });
    const reveal = jest.spyOn(vscode.window, 'showTextDocument');
    const running = handle({ type: 'startReview', options: { mode: ReviewMode.Workspace } });
    await opening.promise;
    await handle({ type: 'cancelReview' });
    expect(cli.cancel).not.toHaveBeenCalled();
    await handle({ type: 'selectWorkspace' });
    pending.resolve({} as vscode.TextDocument);
    await running;

    expect(reveal).not.toHaveBeenCalled();
    expect(posts.map((msg) => msg.type)).toEqual(['stateChange', 'stateChange', 'workspaceChanged']);
    expect(posts[1]).toMatchObject({ state: 'cancelled' });
    expect(posts.reduce(reducer, initialState).gitState.workspaceFolder?.path).toBe(second.uri.fsPath);
    comments.dispose();
  });

  it('keeps the new thread when a partially mounted review returns after cancellation', async () => {
    const git = new GitService();
    const controller = vscode.comments.createCommentController('test', 'Test');
    const create = jest.spyOn(controller, 'createCommentThread');
    jest.spyOn(vscode.comments, 'createCommentController').mockReturnValue(controller);
    const comments = new CommentProvider();
    const { handle, cli, posts } = sidebar(git, comments);
    const opening = deferred<void>();
    const pending = deferred<vscode.TextDocument>();
    const doc = await vscode.workspace.openTextDocument(vscode.Uri.file(path.join(first.uri.fsPath, 'shared.ts')));
    jest.spyOn(vscode.workspace, 'openTextDocument').mockResolvedValueOnce(doc).mockImplementationOnce(() => {
      opening.resolve();
      return pending.promise;
    });
    cli.review.mockResolvedValueOnce({ ...result, comments: [suggestion, suggestion] })
      .mockResolvedValueOnce({ ...result, comments: [{ ...suggestion, content: 'New review' }] });
    const start = () => handle({ type: 'startReview', options: { mode: ReviewMode.Workspace } });
    const old = start();
    await opening.promise;
    const dispose = jest.spyOn(create.mock.results[0].value as vscode.CommentThread, 'dispose');
    await handle({ type: 'cancelReview' });
    expect(dispose).toHaveBeenCalledTimes(1);
    await handle({ type: 'selectWorkspace' });
    await start();
    const count = posts.length;
    pending.resolve(doc);
    await old;
    expect(posts).toHaveLength(count);
    expect(create).toHaveBeenCalledTimes(2);
    expect(comments.indexOfThread(create.mock.results[1].value)).toBe(0);
    const state = posts.reduce(reducer, initialState);
    expect(state.session.result?.comments.map(c => c.content)).toEqual(['New review']);
    expect(state.commentJumpable).toEqual({ 0: true });
    comments.dispose();
  });

  it('keeps review results available when inline comment mounting fails', async () => {
    const { handle, cli, comments, posts } = sidebar();
    const reviewed = { ...result, comments: [{ path: 'shared.ts', content: 'Review finding', startLine: 1, endLine: 1 }] };
    cli.review.mockResolvedValue(reviewed);
    comments.show.mockRejectedValue(new Error('Editor is unavailable'));

    await expect(handle({ type: 'startReview', options: { mode: ReviewMode.Workspace } })).resolves.toBeUndefined();

    expect(posts).toContainEqual({ type: 'reviewDone', result: reviewed });
    expect(posts.reduce(reducer, initialState).view).toBe('done');
    expect(posts).toContainEqual({
      type: 'logLine', line: { level: 'warn', text: '[ocr] Unable to display inline comments: Editor is unavailable' },
    });
    await handle({ type: 'selectWorkspace' });
    expect(posts).toContainEqual(expect.objectContaining({ type: 'workspaceChanged' }));
  });

  it('keeps results visible without jump links when the repository disappears during review', async () => {
    const git = new GitService(undefined, second);
    const comments = new CommentProvider();
    const { handle, cli, posts } = sidebar(git, comments);
    const reviewed = { ...result, comments: [{ path: 'shared.ts', content: 'Review finding', startLine: 1, endLine: 1 }] };
    cli.review.mockImplementation(async () => {
      await rm(path.join(second.uri.fsPath, '.git'), { recursive: true, force: true });
      return reviewed;
    });

    await handle({ type: 'startReview', options: { mode: ReviewMode.Workspace } });

    expect(posts).toContainEqual({
      type: 'commentSync', comments: [{ index: 0, status: 'pending', jumpable: false }],
    });
    const state = posts.reduce(reducer, initialState);
    expect(state.view).toBe('done');
    expect(state.session.result).toEqual(reviewed);
    expect(state.commentJumpable[0]).toBe(false);
    const edit = jest.spyOn(vscode.workspace, 'applyEdit');
    await comments.apply(0);
    expect(edit).not.toHaveBeenCalled();
    comments.dispose();
  });

  it('keeps visible project options tied to their repository while the next project loads', async () => {
    const git = new GitService();
    const selected = git.forWorkspace(second);
    const state = await selected.getState(ReviewMode.Workspace);
    const pending = deferred<typeof state>();
    const loading = deferred<void>();
    jest.spyOn(git, 'forWorkspace').mockReturnValue(selected);
    jest.spyOn(selected, 'getState').mockImplementation(() => { loading.resolve(); return pending.promise; });
    const { handle, cli } = sidebar(git);
    const switching = handle({ type: 'selectWorkspace' });
    await loading.promise;

    await handle({ type: 'startReview', options: { mode: ReviewMode.Workspace } });
    pending.resolve(state);
    await switching;

    expect(cli.review.mock.calls[0][1]).toBe(first.uri.fsPath);
  });

  it('does not start a review outside a Git repository', async () => {
    const git = new GitService(undefined, { name: 'non-git', index: 2, uri: vscode.Uri.file(temp) });
    const { handle, cli, posts } = sidebar(git);

    await handle({ type: 'startReview', options: { mode: ReviewMode.Workspace } });

    expect(cli.review).not.toHaveBeenCalled();
    expect(posts).toContainEqual(expect.objectContaining({ type: 'stateChange', state: 'failed' }));
  });

  it('ignores actions from a cleared review, including an edit waiting for its document', async () => {
    const git = new GitService();
    const comments = new CommentProvider();
    const { handle } = sidebar(git, comments);
    await comments.show([suggestion], { mode: ReviewMode.Workspace }, git);
    const document = await vscode.workspace.openTextDocument(vscode.Uri.file(path.join(first.uri.fsPath, 'shared.ts')));
    const pending = deferred<vscode.TextDocument>();
    const open = jest.spyOn(vscode.workspace, 'openTextDocument').mockReturnValueOnce(pending.promise);
    const edit = jest.spyOn(vscode.workspace, 'applyEdit');
    const reveal = jest.spyOn(vscode.window, 'showTextDocument');
    const applying = comments.apply(0);
    await handle({ type: 'selectWorkspace' });
    await comments.apply(0);
    await comments.jumpTo(0);
    expect(open).toHaveBeenCalledTimes(1);
    expect(reveal).not.toHaveBeenCalled();

    pending.resolve({ ...document, save: async () => true });
    await applying;
    expect(edit).not.toHaveBeenCalled();
    comments.dispose();
  });

  it('does not publish an old edit status to the next review after a save', async () => {
    const git = new GitService();
    const comments = new CommentProvider();
    const { handle, posts } = sidebar(git, comments);
    const saving = deferred<void>();
    const saved = deferred<boolean>();
    await comments.show([suggestion], { mode: ReviewMode.Workspace }, git);
    const document = await vscode.workspace.openTextDocument(vscode.Uri.file(path.join(first.uri.fsPath, 'shared.ts')));
    jest.spyOn(vscode.workspace, 'openTextDocument').mockResolvedValueOnce({
      ...document,
      save: () => { saving.resolve(); return saved.promise; },
    });
    const applying = comments.apply(0);
    await saving.promise;
    await handle({ type: 'selectWorkspace' });
    await comments.show([suggestion], { mode: ReviewMode.Workspace }, git.forWorkspace(second));
    saved.resolve(true);
    await applying;
    expect(posts.reduce(reducer, initialState).commentStatus[0]).toBe('pending');
    comments.dispose();
  });

  it('isolates file statuses when a cancelled commit lookup finishes during a new review', async () => {
    const git = new GitService();
    const comments = new CommentProvider();
    const started = deferred<void>();
    const lookup = deferred<FileChange[]>();
    jest.spyOn(git, 'getCommitFiles').mockImplementationOnce(() => {
      started.resolve();
      return lookup.promise;
    }).mockResolvedValue([{ path: suggestion.path, status: 'modified' }]);
    const old = comments.show([suggestion], { mode: ReviewMode.Commit, commit: 'HEAD^' }, git);
    await started.promise;
    comments.clear();
    const reading = deferred<void>();
    const diff = deferred<null>();
    const sides = jest.spyOn(git, 'buildCommentDiffUris').mockImplementationOnce(() => {
      reading.resolve();
      return diff.promise;
    }).mockResolvedValue(null);
    const current = comments.show([suggestion, suggestion], { mode: ReviewMode.Commit, commit: 'HEAD' }, git);
    await reading.promise;
    lookup.resolve([{ path: suggestion.path, status: 'deleted' }]);
    await old;
    diff.resolve(null);
    await current;
    expect(sides.mock.calls.map(([, status]) => status)).toEqual(['modified', 'modified']);
    comments.dispose();
  });

  it('syncs a commit comment when the diff opens before its editor is visible', async () => {
    const git = new GitService();
    const cwd = first.uri.fsPath;
    await execFileAsync('git', ['add', 'shared.ts'], { cwd });
    await execFileAsync('git', ['-c', 'user.name=Test', '-c', 'user.email=test@example.org', 'commit', '-qm', 'init'], { cwd });
    await writeFile(path.join(cwd, 'shared.ts'), 'changed\n');
    await execFileAsync('git', ['-c', 'user.name=Test', '-c', 'user.email=test@example.org', 'commit', '-qam', 'edit'], { cwd });
    jest.spyOn(vscode.extensions, 'getExtension').mockReturnValue({
      isActive: true, exports: { getAPI: () => ({ toGitUri: (uri: vscode.Uri) => uri }) },
    } as any);
    const comments = new CommentProvider();
    const sync = jest.fn();
    comments.onSync(sync);
    const uri = vscode.Uri.file(path.join(cwd, suggestion.path));
    const editor = { document: { uri }, revealRange: jest.fn() };
    const input = new vscode.TabInputTextDiff(vscode.Uri.file('parent'), uri);
    const active = jest.replaceProperty(vscode.window.tabGroups.activeTabGroup, 'activeTab', { input } as vscode.Tab);
    const visible = jest.replaceProperty(vscode.window, 'visibleTextEditors', []);
    try {
      await comments.show([suggestion], { mode: ReviewMode.Commit, commit: 'HEAD' }, git);
      expect(sync).toHaveBeenCalledWith([{ index: 0, status: 'pending', jumpable: true }]);
      visible.replaceValue([editor as unknown as vscode.TextEditor]);
      await comments.jumpTo(0);
      expect(editor.revealRange).toHaveBeenCalledWith(expect.any(vscode.Range), vscode.TextEditorRevealType.InCenter);
    } finally {
      active.restore();
      visible.restore();
      comments.dispose();
    }
  });

  it('mounts and applies comments in the reviewed repository after selection changes', async () => {
    const secondGit = new GitService(undefined, second);
    const open = jest.spyOn(vscode.workspace, 'openTextDocument').mockResolvedValue({
      lineCount: 2, lineAt: () => ({ text: 'second project' }), save: async () => true,
    } as any);
    const apply = jest.spyOn(vscode.workspace, 'applyEdit').mockResolvedValue(true);
    const controller = vscode.comments.createCommentController('test', 'Test');
    const createThread = jest.spyOn(controller, 'createCommentThread');
    jest.spyOn(vscode.comments, 'createCommentController').mockReturnValue(controller);
    const comments = new CommentProvider();
    await comments.show([suggestion], { mode: ReviewMode.Workspace }, secondGit);
    const thread = createThread.mock.results[0].value as vscode.CommentThread;
    const dispose = jest.spyOn(thread, 'dispose');
    expect(thread.collapsibleState).toBe(vscode.CommentThreadCollapsibleState.Expanded);
    (vscode.workspace as any).workspaceFolders = [first];

    await comments.apply(0);

    expect(open.mock.calls.map(([uri]) => (uri as vscode.Uri).fsPath)).toEqual([
      `${second.uri.fsPath}/shared.ts`, `${second.uri.fsPath}/shared.ts`,
    ]);
    expect(apply).toHaveBeenCalledTimes(1);
    expect(thread.contextValue).toBe('applied');
    expect(thread.collapsibleState).toBe(vscode.CommentThreadCollapsibleState.Collapsed);
    comments.dispose();
    expect(dispose).toHaveBeenCalledTimes(1);
  });
});
