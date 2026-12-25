// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { resolveLocale, t, toHtmlLang } from '@shared/i18n';
import * as vscode from 'vscode';
import { ConfigPanelFocus } from '@shared/configUtils';
import { HostToWebview, WebviewToHost } from '@shared/messages';
import { FileChange, ReviewMode } from '@shared/types';
import { CliService, CustomStorageError } from '../services/CliService';
import { ConfigService } from '../services/ConfigService';
import { GitService } from '../services/GitService';
import { ReviewSession } from '../services/ReviewSession';
import { CommentProvider } from './CommentProvider';

export class SidebarProvider implements vscode.WebviewViewProvider {
  private view?: vscode.WebviewView;
  private activeReview?: { session?: ReviewSession };
  private openConfigPanel?: (focus?: ConfigPanelFocus) => void;
  private gitWatchDisposable?: vscode.Disposable;
  private workspacePickGeneration = 0;

  constructor(
    private extensionUri: vscode.Uri,
    private cli: CliService,
    private config: ConfigService,
    private git: GitService,
    private comments: CommentProvider,
  ) {
    this.comments.onSync((states) => this.post({ type: 'commentSync', comments: states }));
  }

  bindConfigPanel(open: (focus?: ConfigPanelFocus) => void): void {
    this.openConfigPanel = open;
  }

  pushConfig(config: ReturnType<ConfigService['read']>): void {
    this.post({ type: 'config', config });
  }

  resolveWebviewView(view: vscode.WebviewView): void {
    this.view = view;
    view.webview.options = { enableScripts: true, localResourceRoots: [this.extensionUri] };
    view.webview.html = this.html(view.webview);
    view.webview.onDidReceiveMessage((msg: WebviewToHost) => this.handle(msg));

    this.watchWorkspace();
    view.onDidDispose(() => {
      if (this.view !== view) return;
      this.workspacePickGeneration++;
      this.gitWatchDisposable?.dispose();
      this.gitWatchDisposable = undefined;
      this.view = undefined;
    });
  }

  private post(msg: HostToWebview): void {
    this.view?.webview.postMessage(msg);
  }

  private readConfig(): ReturnType<ConfigService['read']> {
    try {
      return this.config.read();
    } catch (error) {
      if (!(error instanceof CustomStorageError)) throw error;
      void vscode.window.showWarningMessage(error.message);
      return null;
    }
  }

  private watchWorkspace(): void {
    this.gitWatchDisposable?.dispose();
    const git = this.git;
    this.gitWatchDisposable = git.watchWorkspaceChanges((gitState) => {
      if (git === this.git) this.post({ type: 'gitState', gitState });
    });
  }

  private async handle(msg: WebviewToHost): Promise<void> {
    const git = this.git;
    switch (msg.type) {
      case 'ready': {
        const config = this.readConfig();
        const gitState = await git.getState(ReviewMode.Workspace);
        const locale = resolveLocale(vscode.env.language);
        if (git === this.git) this.post({ type: 'init', config, gitState, locale });
        break;
      }
      case 'selectWorkspace': {
        if (this.activeReview) break;
        const selection = ++this.workspacePickGeneration;
        const folder = await vscode.window.showWorkspaceFolderPick({
          placeHolder: t(resolveLocale(vscode.env.language), 'ext.selectWorkspace'),
        });
        if (!folder || selection !== this.workspacePickGeneration || folder.uri.fsPath === git.workspaceFolder?.uri.fsPath) break;
        const selected = git.forWorkspace(folder);
        const gitState = await selected.getState(ReviewMode.Workspace);
        if (selection !== this.workspacePickGeneration) break;
        this.git = selected;
        this.comments.clear();
        this.watchWorkspace();
        this.post({
          type: 'workspaceChanged',
          gitState: { ...gitState, workspaceFolder: { name: folder.name, path: folder.uri.fsPath } },
        });
        break;
      }
      case 'getGitState': {
        const gitState = await git.getState(msg.mode);
        if (git === this.git) this.post({ type: 'gitState', gitState });
        break;
      }
      case 'getModeFiles': {
        let files: FileChange[] = [];
        if (msg.mode === ReviewMode.Branch && msg.from && msg.to) {
          files = await git.getBranchDiff(msg.from, msg.to);
        } else if (msg.mode === ReviewMode.Commit && msg.commit) {
          files = await git.getCommitFiles(msg.commit);
        }
        if (git === this.git) this.post({ type: 'modeFiles', mode: msg.mode, files });
        break;
      }
      case 'openFileDiff': {
        const view = this.view;
        await git.openDiff({
          path: msg.path, status: msg.status, mode: msg.mode,
          from: msg.from, to: msg.to, commit: msg.commit,
        }, () => git === this.git && view === this.view);
        break;
      }
      case 'startReview': {
        if (this.activeReview) break;
        // A pending folder pick must not switch the project underneath this review.
        this.workspacePickGeneration++;
        const review: { session?: ReviewSession } = {};
        this.activeReview = review;
        const current = () => this.activeReview === review;
        const post = (message: HostToWebview) => { if (current()) this.post(message); };
        try {
          const cwd = await git.getRepositoryRoot();
          if (!current()) break;
          if (!cwd) {
            post({ type: 'stateChange', state: 'failed', error: t(resolveLocale(vscode.env.language), 'ext.noRepository') });
            break;
          }
          this.comments.clear();
          review.session = new ReviewSession(this.cli, cwd);
          await review.session.run(msg.options, {
            onState: (state, error) => post({ type: 'stateChange', state, error }),
            onLog: (line) => post({ type: 'logLine', line }),
            onDone: async (result) => {
              if (!current()) return;
              review.session = undefined;
              try {
                if (result.comments.length) await this.comments.show(result.comments, msg.options, git);
              } catch (e) {
                post({
                  type: 'logLine',
                  line: { level: 'warn', text: `[ocr] Unable to display inline comments: ${e instanceof Error ? e.message : String(e)}` },
                });
              }
              post({ type: 'reviewDone', result });
            },
          });
        } finally {
          if (current()) this.activeReview = undefined;
        }
        break;
      }
      case 'cancelReview': {
        const review = this.activeReview;
        if (!review) break;
        this.activeReview = undefined;
        review.session?.cancel();
        this.comments.clear();
        this.post({ type: 'stateChange', state: 'cancelled' });
        break;
      }
      case 'openConfigPanel':
        this.openConfigPanel?.(msg.focus);
        break;
      case 'getConfig':
        this.post({ type: 'config', config: this.readConfig() });
        break;
      case 'jumpToComment':
        await this.comments.jumpTo(msg.index);
        break;
      case 'commentAction':
        if (msg.action === 'apply') await this.comments.apply(msg.index);
        else if (msg.action === 'discard') this.comments.discard(msg.index);
        else this.comments.falsePositive(msg.index);
        break;
    }
  }

  private html(webview: vscode.Webview): string {
    const scriptUri = webview.asWebviewUri(vscode.Uri.joinPath(this.extensionUri, 'out', 'webview.js'));
    const nonce = String(Date.now());
    const resolved = resolveLocale(vscode.env.language);
    const lang = toHtmlLang(resolved);
    return `<!DOCTYPE html>
<html lang="${lang}"><head>
<meta charset="UTF-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src ${webview.cspSource} 'unsafe-inline'; script-src 'nonce-${nonce}';">
</head><body><div id="root"></div>
<script nonce="${nonce}" src="${scriptUri}"></script>
</body></html>`;
  }
}
