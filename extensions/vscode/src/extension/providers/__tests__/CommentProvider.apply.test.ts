// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import * as vscode from 'vscode';
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'fs';
import { tmpdir } from 'os';
import { join } from 'path';
import { ReviewComment, ReviewMode } from '@shared/types';
import { GitService } from '../../services/GitService';
import { CommentProvider } from '../CommentProvider';

jest.mock('vscode', () => ({
  ...jest.requireActual('../../../../__mocks__/vscode'),
  comments: { createCommentController: jest.fn() },
  WorkspaceEdit: class {
    edits: Array<{ uri: unknown; range: unknown; text: string }> = [];
    replace(uri: unknown, range: unknown, text: string) { this.edits.push({ uri, range, text }); }
    delete(uri: unknown, range: unknown) { this.replace(uri, range, ''); }
  },
}));

// Exercise real CommentProvider -> anchor resolution -> document replacement,
// keeping the VS Code host boundary small. Accepted edits are saved to a file.
class Document {
  private text: string;
  version = 1;
  constructor(readonly path: string) { this.text = readFileSync(path, 'utf8'); }
  get lineCount() { return this.text.split('\n').length; }
  lineAt(line: number) { return { text: this.text.split('\n')[line].replace(/\r$/, '') }; }
  private offset(line: number, character: number) {
    return this.text.split('\n').slice(0, line).reduce((total, value) => total + value.length + 1, 0) + character;
  }
  getText(range?: vscode.Range) {
    return range ? this.text.slice(this.offset(range.start.line, range.start.character),
      this.offset(range.end.line, range.end.character)) : this.text;
  }
  replace(range: vscode.Range, text: string) {
    const start = this.offset(range.start.line, range.start.character);
    const end = this.offset(range.end.line, range.end.character);
    this.text = this.text.slice(0, start) + text + this.text.slice(end);
    this.version++;
  }
  async save() { writeFileSync(this.path, this.text); return true; }
  change(text: string) { this.text = text; this.version++; writeFileSync(this.path, text); }
}

let directory: string;
let provider: CommentProvider;
let doc: Document;
let applyEdit: jest.Mock;
let errors: jest.SpyInstance;
let beforeEdit: (() => Promise<void>) | undefined;

const finding = (startLine: number, endLine = startLine, suggestionCode = 'fixed();'): ReviewComment => ({
  path: 'source.ts', startLine, endLine, content: 'Replace this code.', suggestionCode,
});

beforeEach(() => {
  directory = mkdtempSync(join(tmpdir(), 'ocr-apply-'));
  const file = join(directory, 'source.ts');
  writeFileSync(file, 'before();\nold();\nbetween();\nlater();\nafter();\n');
  doc = new Document(file);
  beforeEdit = undefined;
  Object.assign(vscode.workspace, { workspaceFolders: [{ uri: vscode.Uri.file(directory) }] });
  jest.spyOn(vscode.workspace, 'openTextDocument').mockResolvedValue(doc as unknown as vscode.TextDocument);
  applyEdit = jest.fn(async (edit: { edits: Array<{ range: vscode.Range; text: string }> }) => {
    // The extension host supplies the document version with a WorkspaceEdit;
    // the workbench rejects it if the user edits before it is applied.
    const version = doc.version;
    if (beforeEdit) await beforeEdit();
    if (doc.version !== version) return false;
    for (const entry of edit.edits) doc.replace(entry.range, entry.text);
    return true;
  });
  Object.assign(vscode.workspace, { applyEdit });
  Object.assign(vscode.window, { showTextDocument: jest.fn().mockResolvedValue(undefined) });
  errors = jest.spyOn(vscode.window, 'showErrorMessage');
  (vscode.comments.createCommentController as jest.Mock).mockReturnValue({
    createCommentThread: jest.fn((_uri, _range, comments) => ({ comments, dispose: jest.fn() })),
    dispose: jest.fn(),
  });
  const git = new GitService();
  jest.spyOn(git, 'prepareReviewFileStatus').mockResolvedValue(undefined);
  jest.spyOn(git, 'getReviewFileStatus').mockResolvedValue('modified');
  jest.spyOn(git, 'readWorkspaceFile').mockImplementation(async () => doc.getText());
  provider = new CommentProvider(vscode.Uri.file(directory), git);
});

afterEach(() => {
  provider.dispose();
  jest.restoreAllMocks();
  rmSync(directory, { recursive: true, force: true });
});

it('applies an unchanged displayed target and saves its replacement', async () => {
  await provider.show([finding(2)], { mode: ReviewMode.Workspace });
  await provider.apply(0);
  expect(readFileSync(doc.path, 'utf8')).toBe('before();\nfixed();\nbetween();\nlater();\nafter();\n');
  expect(applyEdit).toHaveBeenCalledTimes(1);
  expect(errors).not.toHaveBeenCalled();
});

it('retains unrelated edits outside an unchanged suggestion target', async () => {
  await provider.show([finding(2)], { mode: ReviewMode.Workspace });
  doc.change('before();\nold();\nbetween();\nlater();\nmanualFix();\n');
  await provider.apply(0);
  expect(readFileSync(doc.path, 'utf8')).toBe('before();\nfixed();\nbetween();\nlater();\nmanualFix();\n');
  expect(errors).not.toHaveBeenCalled();
});

it.each([
  ['edited target', 'before();\nmanualFix();\nbetween();\nlater();\nafter();\n'],
  ['inserted line above target', 'inserted();\nbefore();\nold();\nbetween();\nlater();\nafter();\n'],
])('preserves workspace edits after display: %s', async (_name, edited) => {
  await provider.show([finding(2)], { mode: ReviewMode.Workspace });
  doc.change(edited);
  await provider.apply(0);
  expect(doc.getText()).toBe(edited);
  expect(readFileSync(doc.path, 'utf8')).toBe(edited);
  expect(applyEdit).not.toHaveBeenCalled();
  expect(errors).toHaveBeenCalledWith(expect.stringContaining('stale'));
});

it('does not shorten the replacement range when the document loses its last lines', async () => {
  await provider.show([finding(4, 5)], { mode: ReviewMode.Workspace });
  const edited = 'before();\nold();\nbetween();\nlater();';
  doc.change(edited);
  await provider.apply(0);
  expect(readFileSync(doc.path, 'utf8')).toBe(edited);
  expect(applyEdit).not.toHaveBeenCalled();
  expect(errors).toHaveBeenCalledWith(expect.stringContaining('stale'));
});

it.each([0, 99])('applies to the displayed anchor when original line %i was relocated', async (line) => {
  await provider.show([{ ...finding(line), existingCode: 'old();' }], { mode: ReviewMode.Workspace });
  await provider.apply(0);
  expect(readFileSync(doc.path, 'utf8')).toBe('before();\nfixed();\nbetween();\nlater();\nafter();\n');
  expect(errors).not.toHaveBeenCalled();
});

it('keeps later targets aligned after a relocated suggestion adds a line', async () => {
  await provider.show([
    { ...finding(99, 99, 'fixed();\nextra();'), existingCode: 'old();' },
    finding(4, 4, 'laterFixed();'),
  ], { mode: ReviewMode.Workspace });
  await provider.apply(0);
  await provider.apply(1);
  expect(readFileSync(doc.path, 'utf8')).toBe('before();\nfixed();\nextra();\nbetween();\nlaterFixed();\nafter();\n');
  expect(applyEdit).toHaveBeenCalledTimes(2);
  expect(errors).not.toHaveBeenCalled();
});

it('abandons a pending apply when its displayed review is cleared', async () => {
  await provider.show([finding(2)], { mode: ReviewMode.Workspace });
  let release!: (document: vscode.TextDocument) => void;
  const pending = new Promise<vscode.TextDocument>((resolve) => { release = resolve; });
  jest.spyOn(vscode.workspace, 'openTextDocument').mockReturnValueOnce(pending);
  const applying = provider.apply(0);
  provider.clear();
  release(doc as unknown as vscode.TextDocument);
  await applying;
  expect(readFileSync(doc.path, 'utf8')).toBe('before();\nold();\nbetween();\nlater();\nafter();\n');
  expect(applyEdit).not.toHaveBeenCalled();
});

it.each(['discard', 'falsePositive'] as const)(
  'abandons a pending apply when the finding is marked %s before its document opens', async (action) => {
    await provider.show([finding(2)], { mode: ReviewMode.Workspace });
    let release!: (document: vscode.TextDocument) => void;
    const pending = new Promise<vscode.TextDocument>((resolve) => { release = resolve; });
    jest.spyOn(vscode.workspace, 'openTextDocument').mockReturnValueOnce(pending);
    const applying = provider.apply(0);
    provider[action](0);
    release(doc as unknown as vscode.TextDocument);
    await applying;
    expect(readFileSync(doc.path, 'utf8')).toBe('before();\nold();\nbetween();\nlater();\nafter();\n');
    expect(applyEdit).not.toHaveBeenCalled();
  },
);

it('preserves an edit made after validation when the host rejects the old document version', async () => {
  await provider.show([finding(2)], { mode: ReviewMode.Workspace });
  const edited = 'before();\nmanualFix();\nbetween();\nlater();\nafter();\n';
  beforeEdit = async () => { doc.change(edited); };
  await provider.apply(0);
  expect(doc.getText()).toBe(edited);
  expect(readFileSync(doc.path, 'utf8')).toBe(edited);
  expect(errors).toHaveBeenCalledWith(expect.stringContaining('stale'));
});

it('keeps a replacement review pending when an earlier accepted edit finishes saving', async () => {
  await provider.show([finding(2, 2, 'fixed();\nextra();')], { mode: ReviewMode.Workspace });
  let entered!: () => void;
  let release!: (saved: boolean) => void;
  const saving = new Promise<void>((resolve) => { entered = resolve; });
  const saved = new Promise<boolean>((resolve) => { release = resolve; });
  jest.spyOn(doc, 'save').mockImplementationOnce(() => { entered(); return saved; });
  const applying = provider.apply(0);
  await saving;
  const sync = jest.fn();
  provider.onSync(sync);
  await provider.show([finding(5, 5, 'laterFixed();')], { mode: ReviewMode.Workspace });
  sync.mockClear();
  release(true);
  await applying;
  expect(sync).not.toHaveBeenCalled();
  await provider.apply(0);
  expect(readFileSync(doc.path, 'utf8')).toBe('before();\nfixed();\nextra();\nbetween();\nlaterFixed();\nafter();\n');
  expect(applyEdit).toHaveBeenCalledTimes(2);
});

it.each([
  ['discard', 'discarded'],
  ['falsePositive', 'falsePositive'],
] as const)('preserves a %s decision made while an accepted edit is saving', async (action, status) => {
  await provider.show([finding(2)], { mode: ReviewMode.Workspace });
  let entered!: () => void;
  let release!: (saved: boolean) => void;
  const saving = new Promise<void>((resolve) => { entered = resolve; });
  const saved = new Promise<boolean>((resolve) => { release = resolve; });
  jest.spyOn(doc, 'save').mockImplementationOnce(() => { entered(); return saved; });
  const sync = jest.fn();
  provider.onSync(sync);
  const applying = provider.apply(0);
  await saving;
  provider[action](0);
  release(true);
  await applying;
  expect(doc.getText()).toBe('before();\nfixed();\nbetween();\nlater();\nafter();\n');
  expect(sync).toHaveBeenLastCalledWith([{ index: 0, status, jumpable: true }]);
});

it('aligns another suggestion as soon as an accepted edit changes the document', async () => {
  await provider.show([
    finding(2, 2, 'fixed();\nextra();'),
    finding(4, 4, 'laterFixed();'),
  ], { mode: ReviewMode.Workspace });
  let entered!: () => void;
  let release!: (saved: boolean) => void;
  const saving = new Promise<void>((resolve) => { entered = resolve; });
  const saved = new Promise<boolean>((resolve) => { release = resolve; });
  jest.spyOn(doc, 'save').mockImplementationOnce(() => { entered(); return saved; });
  const applying = provider.apply(0);
  await saving;
  await provider.apply(1);
  release(true);
  await applying;
  expect(readFileSync(doc.path, 'utf8')).toBe('before();\nfixed();\nextra();\nbetween();\nlaterFixed();\nafter();\n');
  expect(applyEdit).toHaveBeenCalledTimes(2);
  expect(errors).not.toHaveBeenCalled();
});
