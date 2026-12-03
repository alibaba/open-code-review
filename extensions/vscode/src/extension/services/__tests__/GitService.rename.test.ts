// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import * as vscode from 'vscode';
import { execFileSync } from 'child_process';
import { mkdtempSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'fs';
import { tmpdir } from 'os';
import { join, relative } from 'path';
import { ReviewContext, ReviewMode } from '@shared/types';
import { resolveCommentAnchor } from '../../providers/commentAnchor';
import { GitService } from '../GitService';

jest.mock('vscode');

let directory: string;
let base: string;
let head: string;
let service: GitService;
const oldPath = 'src/before file[old].ts';
const newPath = 'src/after file[new].ts';
const oldContent = Array.from({ length: 30 }, (_, i) => `const value${i} = ${i};`).join('\n') + '\n';
const newContent = oldContent.replace('const value5 = 5;\n', '');

function git(...args: string[]): string {
  return execFileSync('git', args, { cwd: directory, encoding: 'utf8' }).trim();
}

beforeEach(() => {
  directory = mkdtempSync(join(tmpdir(), 'ocr-rename-'));
  git('init', '--quiet');
  git('config', 'user.name', 'OCR Test');
  git('config', 'user.email', 'ocr-test@example.com');
  git('config', 'diff.renames', 'false');
  mkdirSync(join(directory, 'src'));
  writeFileSync(join(directory, oldPath), oldContent);
  git('add', '.');
  git('commit', '--quiet', '-m', 'initial');
  base = git('rev-parse', 'HEAD');
  git('mv', oldPath, newPath);
  writeFileSync(join(directory, newPath), newContent);
  git('add', '.');
  git('commit', '--quiet', '-m', 'rename and remove a line');
  head = git('rev-parse', 'HEAD');
  const api = {
    repositories: [{ rootUri: vscode.Uri.file(directory) }],
    toGitUri: (uri: vscode.Uri, ref: string) => ({
      ...uri, scheme: 'git', query: JSON.stringify({ ref }),
    }),
  };
  jest.spyOn(vscode.extensions, 'getExtension').mockReturnValue({
    isActive: true, exports: { getAPI: () => api },
  } as vscode.Extension<any>);
  Object.assign(vscode.workspace, { workspaceFolders: [{ uri: vscode.Uri.file(directory) }] });
  Object.assign(vscode.window, { showTextDocument: jest.fn().mockResolvedValue(undefined) });
  service = new GitService();
});

afterEach(() => {
  jest.restoreAllMocks();
  rmSync(directory, { recursive: true, force: true });
});

function context(mode: ReviewMode): ReviewContext {
  return { mode, from: base, to: head, commit: head };
}

function snapshot(uri: vscode.Uri): string {
  if (uri.scheme !== 'git') return readFileSync(uri.fsPath, 'utf8');
  const ref = JSON.parse(uri.query).ref;
  const file = relative(directory, uri.fsPath).replace(/\\/g, '/');
  return execFileSync('git', ['show', `${ref}:${file}`], { cwd: directory, encoding: 'utf8' });
}

it.each([ReviewMode.Workspace, ReviewMode.Commit, ReviewMode.Branch])(
  'opens both real file versions for a renamed file in %s mode', async (mode) => {
    if (mode === ReviewMode.Workspace) git('reset', '--soft', base);
    const files = mode === ReviewMode.Workspace ? (await service.getState(mode)).workspaceFiles
      : mode === ReviewMode.Commit ? await service.getCommitFiles(head) : await service.getBranchDiff(base, head);
    expect(files).toEqual([expect.objectContaining({ path: newPath, status: 'renamed' })]);
    const open = jest.spyOn(vscode.commands, 'executeCommand');
    await service.openDiff({ path: newPath, status: 'renamed', ...context(mode) });
    const [command, left, right] = open.mock.calls[0];
    expect(command).toBe('vscode.diff');
    expect((left as vscode.Uri).fsPath).toBe(join(directory, oldPath));
    expect(snapshot(left as vscode.Uri)).toBe(oldContent);
    expect(snapshot(right as vscode.Uri)).toBe(newContent);
  },
);

it.each([ReviewMode.Commit, ReviewMode.Branch])(
  'uses the original path for the old side of a renamed comment diff in %s mode', async (mode) => {
    const ctx = context(mode);
    await service.prepareReviewFileStatus(ctx);
    const diff = await service.buildCommentDiffUris(newPath, 'renamed', ctx);
    expect(diff).not.toBeNull();
    expect(diff!.left.fsPath).toBe(join(directory, oldPath));
    expect(snapshot(diff!.left)).toBe(oldContent);
    expect(snapshot(diff!.right)).toBe(newContent);
  },
);

it('relocates an old-side snippet using the original path after a rename', async () => {
  const ctx = context(ReviewMode.Commit);
  await service.prepareReviewFileStatus(ctx);
  const anchor = await resolveCommentAnchor({
    path: newPath, startLine: 0, endLine: 0, content: 'Review the removed declaration.', existingCode: 'const value5 = 5;',
  }, ctx, {
    repoRoot: directory,
    fileStatus: (path) => service.getReviewFileStatus(path),
    readAtRef: (ref, path) => service.readFileAtRef(ref, path),
    readWorkspace: (path) => service.readWorkspaceFile(path),
    buildDiffUris: (path, status) => service.buildCommentDiffUris(path, status, ctx),
    toGitUri: async (path, ref) => (await service.createGitFileUri(path, ref))!,
  });
  expect(anchor.kind).toBe('mountable');
  if (anchor.kind !== 'mountable') return;
  expect(anchor.side).toBe('left');
  expect(anchor.uri.fsPath).toBe(join(directory, oldPath));
  expect(anchor.range.start.line).toBe(5);
  expect(snapshot(anchor.uri)).toBe(oldContent);
});

it('keeps both sides of a modified file on the same path', async () => {
  const changed = newContent + 'const extra = true;\n';
  writeFileSync(join(directory, newPath), changed);
  git('add', '.');
  git('commit', '--quiet', '-m', 'modify without renaming');
  const commit = git('rev-parse', 'HEAD');
  const open = jest.spyOn(vscode.commands, 'executeCommand');
  await service.openDiff({ path: newPath, status: 'modified', mode: ReviewMode.Commit, commit });
  const [, left, right] = open.mock.calls[0];
  expect((left as vscode.Uri).fsPath).toBe(join(directory, newPath));
  expect(snapshot(left as vscode.Uri)).toBe(newContent);
  expect(snapshot(right as vscode.Uri)).toBe(changed);
});

it('retains rename metadata when detection is already enabled in the repository', async () => {
  git('config', 'diff.renames', 'true');
  const expected = [{ path: newPath, status: 'renamed', oldPath }];
  expect(await service.getCommitFiles(head)).toEqual(expected);
  expect(await service.getBranchDiff(base, head)).toEqual(expected);
});

it('keeps the rename and its changed lines when falling back to patch text', async () => {
  jest.spyOn(vscode.commands, 'executeCommand').mockRejectedValueOnce(new Error('diff editor unavailable'));
  const open = jest.spyOn(vscode.workspace, 'openTextDocument').mockResolvedValue({} as vscode.TextDocument);
  await service.openDiff({ path: newPath, status: 'renamed', ...context(ReviewMode.Commit) });
  const { content } = open.mock.calls[0][0] as { content: string };
  expect(content).toContain(`rename from ${oldPath}`);
  expect(content).toContain(`rename to ${newPath}`);
  expect(content).toContain('-const value5 = 5;');
  expect(content).not.toContain('new file mode');
});
