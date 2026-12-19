// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { t, resolveLocale } from '@shared/i18n';
import * as vscode from 'vscode';
import { readFile } from 'fs/promises';
import { execFile, spawn } from 'child_process';
import { GitState, FileChange, ReviewMode, ReviewContext } from '@shared/types';
import { buildWorkspaceFiles, branchRefCandidates, parseNameStatus, pickRepoRoot } from './gitMap';

const WORKSPACE_REFRESH_DEBOUNCE_MS = 300;

export class GitService {
  private api: any | null = null;
  private cache: GitState = { branches: [], currentBranch: '', recentCommits: [], workspaceFiles: [] };
  private reviewFileStatus = new Map<string, FileChange['status']>();
  private commitParentKnown = new Map<string, boolean>();
  private emptyTreeId: string | null = null;
  private cacheRoot: string | null = null;

  constructor(private log?: vscode.OutputChannel) {}

  private trace(msg: string): void {
    this.log?.appendLine(`[git] ${msg}`);
  }

  private async ensureApi(): Promise<any | null> {
    if (this.api) return this.api;
    const ext = vscode.extensions.getExtension('vscode.git');
    if (!ext) return null;
    const exports = ext.isActive ? ext.exports : await ext.activate();
    if (!exports?.getAPI) return null;
    this.api = exports.getAPI(1);
    return this.api;
  }

  /**
   * Choose the repository matching the workspace. Nested repository ordering is unstable,
   * so taking [0] directly may select a child repository.
   */
  private selectRepo(api: any): any | null {
    const repos: any[] = api.repositories;
    if (!repos || repos.length === 0) return null;
    const ws = vscode.workspace.workspaceFolders?.[0].uri.fsPath;
    const root = pickRepoRoot(repos.map((r) => r.rootUri?.fsPath ?? ''), ws);
    return repos.find((r) => (r.rootUri?.fsPath ?? '') === root) ?? repos[0];
  }

  /** Wait for at least one repository (the Git extension scans asynchronously and may initially return none). */
  private async waitForRepo(timeoutMs = 5000): Promise<any | null> {
    const api = await this.ensureApi();
    if (!api) return null;
    if (api.repositories.length > 0) return this.selectRepo(api);

    return new Promise((resolve) => {
      let done = false;
      const finish = (repo: any | null) => {
        if (done) return;
        done = true;
        disposable?.dispose();
        clearInterval(poll);
        clearTimeout(timer);
        resolve(repo);
      };
      const disposable = api.onDidOpenRepository?.(() => finish(this.selectRepo(api)));
      const poll = setInterval(() => {
        if (api.repositories.length > 0) finish(this.selectRepo(api));
      }, 200);
      const timer = setTimeout(() => finish(this.selectRepo(api)), timeoutMs);
    });
  }

  async getState(mode: ReviewMode): Promise<GitState> {
    const empty: GitState = { branches: [], currentBranch: '', recentCommits: [], workspaceFiles: [] };

    if (mode === ReviewMode.Workspace) {
      await this.refreshWorkspaceFiles();
      return { ...this.cache };
    }

    const repo = await this.waitForRepo();
    if (!repo) {
      this.trace(`getState(${mode}): no repo`);
      return empty;
    }

    try {
      this.cache.currentBranch = repo.state.HEAD?.name || '';
    } catch { /* ignore */ }

    if (mode === ReviewMode.Branch) {
      await this.refreshBranches(repo);
    } else if (mode === ReviewMode.Commit) {
      await this.refreshRecentCommits(repo);
    }

    return { ...this.cache };
  }

  /**
   * Subscribe to VS Code Git repository state changes and debounce workspace file list refreshes.
   * Keep staged, working tree, and untracked changes up to date in the sidebar workspace mode.
   */
  watchWorkspaceChanges(onUpdate: (state: GitState) => void): vscode.Disposable {
    const cleanups: vscode.Disposable[] = [];
    let debounceTimer: ReturnType<typeof setTimeout> | undefined;
    let repoDisposable: vscode.Disposable | undefined;
    let cancelled = false;

    const scheduleRefresh = () => {
      if (debounceTimer) clearTimeout(debounceTimer);
      debounceTimer = setTimeout(() => {
        debounceTimer = undefined;
        void this.refreshWorkspaceFiles().then(() => {
          if (!cancelled) onUpdate({ ...this.cache });
        });
      }, WORKSPACE_REFRESH_DEBOUNCE_MS);
    };

    const attachRepo = (repo: any) => {
      repoDisposable?.dispose();
      repoDisposable = repo?.state?.onDidChange?.(scheduleRefresh);
    };

    void this.ensureApi().then(async (api) => {
      if (!api || cancelled) return;

      const repo = await this.waitForRepo();
      if (!cancelled && repo) attachRepo(repo);

      if (api.onDidOpenRepository) {
        cleanups.push(api.onDidOpenRepository(() => {
          if (cancelled) return;
          const selected = this.selectRepo(api);
          if (selected) attachRepo(selected);
        }));
      }
    });

    return new vscode.Disposable(() => {
      cancelled = true;
      if (debounceTimer) clearTimeout(debounceTimer);
      repoDisposable?.dispose();
      for (const d of cleanups) d.dispose();
    });
  }

  /** In workspace mode, refresh only changed files without waiting for the Git extension or fetching branches and history. */
  private async refreshWorkspaceFiles(): Promise<void> {
    const root = await this.repoRootFast();
    if (!root) {
      this.cache.workspaceFiles = [];
      return;
    }

    try {
      const [diffHeadOut, untrackedOut] = await Promise.all([
        // HEAD does not exist before the first commit; fall back to the index below.
        runGit(root, ['diff', '--name-status', 'HEAD']).catch(() => ''),
        runGit(root, ['ls-files', '--others', '--exclude-standard']),
      ]);
      let diffCachedOut = '';
      if (!diffHeadOut.trim()) {
        diffCachedOut = await runGit(root, ['diff', '--cached', '--name-status']);
      }
      this.cache.workspaceFiles = buildWorkspaceFiles(diffHeadOut, diffCachedOut, untrackedOut);
      this.trace(`refreshWorkspaceFiles: root=${root} files=${this.cache.workspaceFiles.length}`);
    } catch (e) {
      this.trace(`refreshWorkspaceFiles failed: ${e instanceof Error ? e.message : String(e)}`);
      this.cache.workspaceFiles = [];
    }
  }

  /** Resolve the repository root with git rev-parse without waiting for VS Code Git extension initialization. */
  private async repoRootFast(): Promise<string | null> {
    const ws = vscode.workspace.workspaceFolders?.[0].uri.fsPath;
    if (!ws) return null;
    try {
      const out = await runGit(ws, ['rev-parse', '--show-toplevel']);
      const root = out.trim();
      return root || null;
    } catch {
      return null;
    }
  }

  private async refreshBranches(repo: any): Promise<void> {
    try {
      const refs = await repo.getBranches({ remote: true });
      this.cache.branches = refs.map((r: any) => r.name).filter(Boolean);
    } catch {
      this.cache.branches = [];
    }
  }

  private async refreshRecentCommits(repo: any): Promise<void> {
    try {
      const commits = await repo.log({ maxEntries: 20 });
      this.cache.recentCommits = commits.map((c: any) => ({
        sha: c.hash.slice(0, 7),
        message: c.message.split('\n')[0],
        relativeTime: formatRelative(c.authorDate),
      }));
    } catch {
      this.cache.recentCommits = [];
    }
  }

  /** Compare branches using a three-dot diff from the merge base. */
  async getBranchDiff(from: string, to: string): Promise<FileChange[]> {
    const root = await this.repoRoot();
    if (!root || !from || !to) return [];

    const resolvedFrom = await this.resolveGitRef(root, from);
    const resolvedTo = await this.resolveGitRef(root, to);
    if (!resolvedFrom || !resolvedTo) {
      this.trace(`getBranchDiff: unresolved ref from=${from} to=${to}`);
      return [];
    }

    try {
      const out = await runGit(root, ['diff', '--name-status', `${resolvedFrom}...${resolvedTo}`]);
      const files = parseNameStatus(out);
      this.trace(`getBranchDiff(${resolvedFrom}...${resolvedTo}): files=${files.length}`);
      return files;
    } catch (e) {
      this.trace(`getBranchDiff failed: ${e instanceof Error ? e.message : String(e)}`);
      return [];
    }
  }

  private async resolveGitRef(root: string, ref: string): Promise<string | null> {
    for (const candidate of branchRefCandidates(ref)) {
      try {
        const out = await runGit(root, ['rev-parse', '--verify', candidate]);
        if (out.trim()) return candidate;
      } catch { /* try next candidate */ }
    }
    return null;
  }

  /** List files changed in a single commit relative to its parent. */
  async getCommitFiles(sha: string): Promise<FileChange[]> {
    const root = await this.repoRoot();
    if (!root || !sha) return [];
    try {
      const out = await runGit(root, [
        'show',
        '--diff-merges=first-parent',
        '--name-status',
        '--format=',
        '--end-of-options',
        sha,
      ]);
      const files = parseNameStatus(out);
      this.trace(`getCommitFiles(${sha}): files=${files.length}`);
      return files;
    } catch (e) {
      this.trace(`getCommitFiles failed: ${e instanceof Error ? e.message : String(e)}`);
      return [];
    }
  }

  private async repoRoot(): Promise<string | null> {
    const repo = await this.waitForRepo();
    const root = !repo
      ? this.repoRootFast()
      : repo.rootUri?.fsPath
        ?? vscode.workspace.workspaceFolders?.[0].uri.fsPath
        ?? process.cwd();
    if (root) this.syncCacheRoot(root);
    return root;
  }

  private syncCacheRoot(root: string): void {
    if (this.cacheRoot === root) return;
    this.cacheRoot = root;
    this.commitParentKnown.clear();
    this.emptyTreeId = null;
  }

  private tryToGitUri(api: any, fileUri: vscode.Uri, ref: string): vscode.Uri | null {
    try {
      if (typeof api?.toGitUri !== 'function') return null;
      return api.toGitUri(fileUri, ref);
    } catch (e) {
      this.trace(`toGitUri failed: ${e instanceof Error ? e.message : String(e)}`);
      return null;
    }
  }

  /**
   * Verify the commit has a parent (`rev-parse --verify <commit>^` succeeds).
   * A missing revision means the commit is root; any other git failure is an
   * execution problem and keeps the historical parented behavior so a transient
   * error never flips a normal commit into root-commit mode.
   */
  private async hasParentCommit(commit: string): Promise<boolean> {
    const root = await this.repoRoot();
    if (!root) return false;
    let cacheKey: string | null = null;
    try {
      // Resolve to an object id first so a symbolic ref (HEAD/main) is not
      // pinned for the session after the repository is rewritten.
      const resolved = (await runGit(root, ['rev-parse', '--verify', '--end-of-options', `${commit}^{commit}`])).trim();
      if (resolved) {
        cacheKey = `${root}\0${resolved}`;
        const known = this.commitParentKnown.get(cacheKey);
        if (known !== undefined) return known;
      }
    } catch (e) {
      this.trace(`hasParentCommit(${commit}): ${e instanceof Error ? e.message : String(e)}`);
      return !isMissingRevisionError(e);
    }
    try {
      const out = await runGit(root, ['rev-parse', '--verify', '--end-of-options', `${commit}^`]);
      const hasParent = Boolean(out.trim());
      if (hasParent && cacheKey) this.commitParentKnown.set(cacheKey, true);
      return hasParent;
    } catch (e) {
      this.trace(`hasParentCommit(${commit}): ${e instanceof Error ? e.message : String(e)}`);
      return !isMissingRevisionError(e);
    }
  }

  /**
   * Compute the repository's empty-tree id — the ref VS Code's git extension
   * renders as zero bytes (sha1 and sha256 alike), so a root commit's files
   * diff as fully added. `--stdin` with a closed stdin keeps this
   * cross-platform (no /dev/null path), so this spawns instead of execFile:
   * execFile leaves the child's stdin pipe open and `hash-object --stdin`
   * would wait for EOF forever. Without `-w` this only prints the id and writes
   * no object. Memoized per repository root; null on git failure (callers
   * degrade to the historical sides).
   */
  private async emptyTreeRef(): Promise<string | null> {
    const root = await this.repoRoot();
    if (!root) return null;
    if (this.emptyTreeId) return this.emptyTreeId;
    try {
      const out = await new Promise<string>((resolve, reject) => {
        const child = spawn('git', ['-c', 'core.quotepath=false', 'hash-object', '-t', 'tree', '--stdin'], {
          cwd: root,
          stdio: ['ignore', 'pipe', 'ignore'],
        });
        let stdout = '';
        child.stdout?.on('data', (d: Buffer) => { stdout += d; });
        child.on('error', reject);
        child.on('close', (code) => {
          if (code === 0) resolve(stdout);
          else reject(new Error(`git hash-object exited ${code}`));
        });
      });
      const id = out.trim();
      if (id) this.emptyTreeId = id;
      return this.emptyTreeId;
    } catch {
      return null;
    }
  }

  /**
   * Resolve both sides and commit-mode metadata for one file. Shared by
   * openDiff and buildCommentDiffUris so the empty-tree/deleted-file rules and
   * URI construction cannot drift between the sidebar and comment paths.
   */
  private async resolveCommitDiff(
    api: any,
    root: string,
    relPath: string,
    status: FileChange['status'],
    commit: string,
  ): Promise<{
    refs: ReturnType<typeof commitDiffRefs>;
    left: vscode.Uri;
    right: vscode.Uri;
    title: string;
    fallbackRange?: string;
  }> {
    const hasParent = await this.hasParentCommit(commit);
    const refs = commitDiffRefs(commit, status, hasParent);
    const emptyTree = refs.rootLeft ? await this.emptyTreeRef() : null;
    const fileUri = vscode.Uri.file(`${root}/${relPath}`);
    const rootLeftUri = refs.rootLeft && emptyTree ? this.tryToGitUri(api, fileUri, emptyTree) : null;
    const left = rootLeftUri ?? await this.resolveDiffSide(api, root, relPath, refs.leftRef, status, 'left');
    const right = await this.resolveDiffSide(api, root, relPath, refs.rightRef, status, 'right');
    const fallbackRange = hasParent ? `${commit}^..${commit}` : (emptyTree ? `${emptyTree}..${commit}` : undefined);
    return { refs, left, right, title: `${relPath} (${refs.label})`, fallbackRange };
  }

  /** Open a review file in the native VS Code diff view. Each of the three modes determines its left and right sides. */
  async openDiff(opts: {
    path: string; status: FileChange['status'];
    mode: ReviewMode; from?: string; to?: string; commit?: string;
  }): Promise<void> {
    const api = await this.ensureApi();
    const root = await this.repoRoot();
    if (!api || !root) return;

    const fileUri = vscode.Uri.file(`${root}/${opts.path}`);

    if (opts.status === 'binary') {
      if (opts.mode === ReviewMode.Workspace) {
        try { await vscode.window.showTextDocument(fileUri, { preview: true }); } catch { /* ignore */ }
      }
      return;
    }

    if (opts.mode === ReviewMode.Workspace) {
      const emptyRef = '';
      const left = this.tryToGitUri(api, fileUri, opts.status === 'added' ? emptyRef : 'HEAD') ?? this.emptySideUri();
      const right = opts.status === 'deleted'
        ? this.tryToGitUri(api, fileUri, emptyRef) ?? this.emptySideUri()
        : fileUri;
      const label = t(resolveLocale(vscode.env.language), 'ext.git.workspaceVsHead');
      await this.presentDiff(left, right, `${opts.path} (${label})`);
      return;
    }

    if (opts.mode === ReviewMode.Commit && opts.commit) {
      // A root commit diffs against the empty tree: the left side renders
      // zero bytes (fully added) and the range is a working patch fallback.
      const diff = await this.resolveCommitDiff(api, root, opts.path, opts.status, opts.commit);
      await this.presentResolvedDiff(diff.left, diff.right, diff.title, root, opts.path, diff.fallbackRange);
      return;
    }

    if (opts.mode === ReviewMode.Branch && opts.from && opts.to) {
      const resolvedFrom = await this.resolveGitRef(root, opts.from);
      const resolvedTo = await this.resolveGitRef(root, opts.to);
      if (!resolvedFrom || !resolvedTo) return;
      const base = (await this.mergeBase(root, resolvedFrom, resolvedTo)) || resolvedFrom;
      const label = `${resolvedFrom}...${resolvedTo}`;
      const leftRef = opts.status === 'added' ? null : base;
      const rightRef = opts.status === 'deleted' ? null : resolvedTo;
      await this.presentRefDiff(api, root, opts.path, opts.status, leftRef, rightRef, `${opts.path} (${label})`, {
        fallbackRange: `${resolvedFrom}...${resolvedTo}`,
      });
    }
  }

  /** In branch or commit mode, build both sides from Git refs or empty files for the native VS Code diff editor. */
  private async presentRefDiff(
    api: any,
    root: string,
    relPath: string,
    status: FileChange['status'],
    leftRef: string | null,
    rightRef: string | null,
    title: string,
    opts: { fallbackRange?: string; leftUri?: vscode.Uri },
  ): Promise<void> {
    const left = opts.leftUri ?? (await this.resolveDiffSide(api, root, relPath, leftRef, status, 'left'));
    const right = await this.resolveDiffSide(api, root, relPath, rightRef, status, 'right');
    await this.presentResolvedDiff(left, right, title, root, relPath, opts.fallbackRange);
  }

  private async presentResolvedDiff(
    left: vscode.Uri,
    right: vscode.Uri,
    title: string,
    root: string,
    relPath: string,
    fallbackRange?: string,
  ): Promise<void> {
    const opened = await this.presentDiff(left, right, title);
    if (!opened && fallbackRange) {
      await this.presentPatchDiff(root, fallbackRange, relPath, title);
    }
  }

  private async resolveDiffSide(
    api: any,
    root: string,
    relPath: string,
    ref: string | null,
    status: FileChange['status'],
    side: 'left' | 'right',
  ): Promise<vscode.Uri> {
    if (side === 'left' && (status === 'added' || !ref)) return this.emptySideUri();
    if (side === 'right' && (status === 'deleted' || !ref)) return this.emptySideUri();
    if (!ref || !(await this.pathExistsAtRef(root, ref, relPath))) return this.emptySideUri();
    return this.tryToGitUri(api, vscode.Uri.file(`${root}/${relPath}`), ref) ?? this.emptySideUri();
  }

  /** Provide an empty side (equivalent to /dev/null) for diffs of added or deleted files. */
  private emptySideUri(): vscode.Uri {
    return vscode.Uri.file(process.platform === 'win32' ? '\\\\.\\NUL' : '/dev/null');
  }

  private async presentDiff(
    left: vscode.Uri,
    right: vscode.Uri,
    title: string,
  ): Promise<boolean> {
    try {
      await vscode.commands.executeCommand('vscode.diff', left, right, title, { preview: true });
      return true;
    } catch (e) {
      this.trace(`presentDiff failed: ${e instanceof Error ? e.message : String(e)}`);
      return false;
    }
  }

  /** As a last resort, show patch text only when the native diff fails. */
  private async presentPatchDiff(
    root: string,
    range: string,
    relPath: string,
    title: string,
  ): Promise<void> {
    let patch = '';
    try {
      patch = await runGit(root, ['diff', range, '--', relPath]);
    } catch (e) {
      this.trace(`presentPatchDiff failed: ${e instanceof Error ? e.message : String(e)}`);
    }
    const doc = await vscode.workspace.openTextDocument({
      content: patch || `# ${title}\n\n(no changes)`,
      language: 'diff',
    });
    await vscode.window.showTextDocument(doc, { preview: true });
  }

  private async pathExistsAtRef(root: string, ref: string, relPath: string): Promise<boolean> {
    try {
      await runGit(root, ['cat-file', '-e', `${ref}:${relPath}`]);
      return true;
    } catch {
      return false;
    }
  }

  private async mergeBase(root: string, from: string, to: string): Promise<string | null> {
    try {
      const out = await runGit(root, ['merge-base', from, to]);
      return out.trim() || null;
    } catch {
      return null;
    }
  }

  /** Cache file statuses before a commit or branch review for use when attaching comments. */
  async prepareReviewFileStatus(ctx: ReviewContext): Promise<void> {
    this.reviewFileStatus.clear();
    if (ctx.mode === ReviewMode.Commit && ctx.commit) {
      const files = await this.getCommitFiles(ctx.commit);
      for (const f of files) this.reviewFileStatus.set(f.path, f.status);
    } else if (ctx.mode === ReviewMode.Branch && ctx.from && ctx.to) {
      const files = await this.getBranchDiff(ctx.from, ctx.to);
      for (const f of files) this.reviewFileStatus.set(f.path, f.status);
    }
  }

  async getReviewFileStatus(path: string): Promise<FileChange['status'] | null> {
    return this.reviewFileStatus.get(path) ?? null;
  }

  async readFileAtRef(ref: string, relPath: string): Promise<string | null> {
    const root = await this.repoRoot();
    if (!root) return null;
    try {
      return await runGit(root, ['show', `${ref}:${relPath}`]);
    } catch {
      return null;
    }
  }

  async readWorkspaceFile(relPath: string): Promise<string | null> {
    const root = await this.repoRoot();
    if (!root) return null;
    try {
      return await readFile(`${root}/${relPath}`, 'utf8');
    } catch {
      return null;
    }
  }

  /** Build the URIs for both diff sides and the Git ref used to attach comments. */
  async buildCommentDiffUris(
    relPath: string,
    status: FileChange['status'],
    ctx: ReviewContext,
  ): Promise<{
    left: vscode.Uri;
    right: vscode.Uri;
    title: string;
    mountRef: string;
    mountSide: 'left' | 'right';
    leftRef: string | null;
    rightRef: string | null;
  } | null> {
    const api = await this.ensureApi();
    const root = await this.repoRoot();
    if (!api || !root) return null;

    if (ctx.mode === ReviewMode.Commit && ctx.commit) {
      const diff = await this.resolveCommitDiff(api, root, relPath, status, ctx.commit);
      return {
        left: diff.left,
        right: diff.right,
        title: diff.title,
        mountRef: diff.refs.mountRef,
        mountSide: diff.refs.mountSide,
        leftRef: diff.refs.leftRef,
        rightRef: diff.refs.rightRef,
      };
    }

    if (ctx.mode === ReviewMode.Branch && ctx.from && ctx.to) {
      const resolvedFrom = await this.resolveGitRef(root, ctx.from);
      const resolvedTo = await this.resolveGitRef(root, ctx.to);
      if (!resolvedFrom || !resolvedTo) return null;
      const base = (await this.mergeBase(root, resolvedFrom, resolvedTo)) || resolvedFrom;
      const label = `${resolvedFrom}...${resolvedTo}`;
      const leftRef = status === 'added' ? null : base;
      const rightRef = status === 'deleted' ? null : resolvedTo;
      const mountRef = status === 'deleted' ? base : resolvedTo;
      const mountSide: 'left' | 'right' = status === 'deleted' ? 'left' : 'right';
      const left = await this.resolveDiffSide(api, root, relPath, leftRef, status, 'left');
      const right = await this.resolveDiffSide(api, root, relPath, rightRef, status, 'right');
      return { left, right, title: `${relPath} (${label})`, mountRef, mountSide, leftRef, rightRef };
    }

    return null;
  }

  async createGitFileUri(relPath: string, ref: string): Promise<vscode.Uri | null> {
    const api = await this.ensureApi();
    const root = await this.repoRoot();
    if (!api || !root) return null;
    return this.tryToGitUri(api, vscode.Uri.file(`${root}/${relPath}`), ref);
  }
}

function runGit(cwd: string, args: string[]): Promise<string> {
  return new Promise((resolve, reject) => {
    execFile('git', ['-c', 'core.quotepath=false', ...args], { cwd, maxBuffer: 10 * 1024 * 1024 }, (err, stdout) => {
      if (err) reject(err);
      else resolve(stdout);
    });
  });
}

function isMissingRevisionError(err: unknown): boolean {
  if (typeof err !== 'object' || err === null) return false;
  const { code, message } = err as { code?: unknown; message?: unknown };
  if (code !== 128 && code !== 1) return false;
  return typeof message === 'string' && /needed a single revision|not a valid object name|unknown revision|bad revision|ambiguous argument|not a valid ref/i.test(message);
}

/**
 * Decide refs, mount point, and label for commit-mode diffs.
 * A parentless (root) commit keeps every file viewable: no dead `<sha>^` refs, and
 * `rootLeft` tells the caller to build the left side from the repository's empty-tree
 * id so files render as fully added (VS Code renders that ref as zero bytes). The
 * mount falls back to the commit itself. With a parent, values match the historical
 * output byte for byte.
 */
export function commitDiffRefs(
  commit: string,
  status: FileChange['status'],
  hasParent: boolean,
): {
  leftRef: string | null;
  rightRef: string | null;
  mountRef: string;
  mountSide: 'left' | 'right';
  label: string;
  rootLeft: boolean;
} {
  if (!hasParent) {
    if (status === 'deleted') {
      return {
        leftRef: commit,
        rightRef: null,
        mountRef: commit,
        mountSide: 'left',
        label: `${commit} ↔ ${commit}`,
        rootLeft: false,
      };
    }
    return {
      leftRef: null,
      rightRef: commit,
      mountRef: commit,
      mountSide: 'right',
      label: `${commit} ↔ ${commit}`,
      rootLeft: true,
    };
  }
  const parent = `${commit}^`;
  return {
    leftRef: status === 'added' ? null : parent,
    rightRef: status === 'deleted' ? null : commit,
    mountRef: status === 'deleted' ? parent : commit,
    mountSide: status === 'deleted' ? 'left' : 'right',
    label: `${parent} ↔ ${commit}`,
    rootLeft: false,
  };
}

function formatRelative(date?: Date): string {
  if (!date) return '';
  const locale = resolveLocale(vscode.env.language);
  const diff = Date.now() - date.getTime();
  const h = Math.floor(diff / 3.6e6);
  if (h < 1) return t(locale, 'ext.git.justNow');
  if (h === 1) return t(locale, 'ext.git.hourAgo');
  if (h < 24) return t(locale, 'ext.git.hoursAgo').replace('{h}', String(h));
  const d = Math.floor(h / 24);
  if (d === 1) return t(locale, 'ext.git.yesterday');
  return t(locale, 'ext.git.daysAgo').replace('{d}', String(d));
}
