// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

class CommentController {
  createCommentThread(uri, range, comments) {
    return { uri, range, comments, canReply: true, label: '', contextValue: '', collapsibleState: 0, dispose() {} };
  }
  dispose() {}
}

module.exports = {
  env: { language: 'en' },
  Uri: { file: (p) => ({ fsPath: p, scheme: 'file' }), joinPath: (...args) => args.join('/') },
  workspace: { workspaceFolders: [{ uri: { fsPath: '/mock' } }], applyEdit: () => Promise.resolve(true), openTextDocument: () => Promise.resolve({ lineCount: 10, lineAt: () => ({ text: '' }) }) },
  window: {
    visibleTextEditors: [],
    tabGroups: { activeTabGroup: { activeTab: undefined } },
    showWorkspaceFolderPick: () => Promise.resolve(undefined), showTextDocument: () => Promise.resolve(), showErrorMessage: () => {}, showWarningMessage: () => Promise.resolve(undefined), createOutputChannel: () => ({ appendLine: () => {}, dispose: () => {} }), createWebviewPanel: () => ({ webview: { html: '', onDidReceiveMessage: () => ({ dispose: () => {} }), asWebviewUri: (u) => u }, onDidDispose: () => ({ dispose: () => {} }), reveal: () => {}, dispose: () => {} }) },
  commands: { registerCommand: () => ({ dispose: () => {} }), executeCommand: () => Promise.resolve() },
  extensions: { getExtension: () => null },
  Disposable: class Disposable {
    constructor(dispose) { this.dispose = dispose; }
    static from(...ds) { return new Disposable(() => ds.forEach((d) => d.dispose())); }
  },
  TabInputTextDiff: class TabInputTextDiff {},
  CommentMode: { Editing: 0, Preview: 1 },
  CommentThreadCollapsibleState: { Collapsed: 0, Expanded: 1 },
  MarkdownString: function (v) { this.value = v; this.isTrusted = false; },
  Range: function (a, b, c, d) { this.start = { line: a, character: b }; this.end = { line: c, character: d }; },
  WorkspaceEdit: function () { this.replace = () => {}; this.delete = () => {}; },
  ThemeIcon: function () {},
  ViewColumn: { One: 1 },
  EventEmitter: function () { this.event = () => {}; this.fire = () => {}; },
  CommentController,
  comments: { createCommentController: () => new CommentController() },
  WebviewViewProvider: function () {},
};
