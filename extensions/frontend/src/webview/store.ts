// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { CliResult, CommentStatus, FileChange, GitState, LogLine, OcrConfig, ReviewMode, ReviewState } from '../shared/types';
import { SupportedLocale } from '../shared/i18n';
import { HostToWebview } from '../shared/messages';

export type AppView = 'idle' | 'running' | 'done' | 'empty' | 'cancelled' | 'failed';
type FilesRequest = { type: 'gitState' | 'modeFiles'; id: string; mode: ReviewMode };

export interface AppState {
  view: AppView;
  config: OcrConfig | null;
  gitState: GitState;
  modeFiles: FileChange[];
  filesLoading: boolean;
  filesRequest: FilesRequest | null;
  gitStateRequest: FilesRequest | null;
  logs: LogLine[];
  session: { state: ReviewState; result: CliResult | null; error?: string };
  commentStatus: Record<number, CommentStatus>;
  commentJumpable: Record<number, boolean>;
  reviewMode: ReviewMode;
  locale: SupportedLocale;
}

export const initialState: AppState = {
  view: 'idle',
  config: null,
  gitState: { branches: [], currentBranch: '', recentCommits: [], workspaceFiles: [] },
  modeFiles: [],
  filesLoading: true,
  filesRequest: null,
  gitStateRequest: null,
  logs: [],
  session: { state: 'idle', result: null },
  commentStatus: {},
  commentJumpable: {},
  reviewMode: ReviewMode.Workspace,
  locale: 'en',
};

const STATE_TO_VIEW: Record<ReviewState, AppView> = {
  idle: 'idle', running: 'running', done: 'done',
  empty: 'empty', cancelled: 'cancelled', failed: 'failed',
};

export type LocalAction =
  | { type: 'filesLoading'; request: FilesRequest }
  | { type: 'startReview'; mode: ReviewMode };

function refreshedGitFields(mode: ReviewMode, gitState: GitState): Partial<GitState> {
  switch (mode) {
    case ReviewMode.Branch:
      return { branches: gitState.branches };
    case ReviewMode.Commit:
      return { recentCommits: gitState.recentCommits };
    default:
      return { workspaceFiles: gitState.workspaceFiles };
  }
}

export function reducer(state: AppState, msg: HostToWebview | LocalAction): AppState {
  switch (msg.type) {
    case 'filesLoading':
      return {
        ...state, filesLoading: true, filesRequest: msg.request, modeFiles: [],
        gitStateRequest: msg.request.type === 'gitState' ? msg.request : state.gitStateRequest,
      };
    case 'startReview':
      return { ...state, reviewMode: msg.mode };
    case 'init':
      return {
        ...state,
        config: msg.config,
        gitState: msg.gitState,
        view: 'idle',
        filesLoading: false,
        filesRequest: null,
        gitStateRequest: null,
        modeFiles: [],
        locale: msg.locale,
      };
    case 'gitState': {
      const request = msg.requestId ? state.gitStateRequest : null;
      if (msg.requestId && request?.id !== msg.requestId) return state;
      const mode = request?.mode ?? ReviewMode.Workspace;
      const completed = state.filesRequest?.type === 'gitState' && state.filesRequest.id === msg.requestId;
      // A metadata request can finish during its comparison request. Merge only
      // the data it refreshed; cached fields in its snapshot may be older than
      // a workspace watcher update. Unidentified watcher messages refresh only
      // workspace data and never complete a requested file-list load.
      return {
        ...state,
        gitState: {
          ...state.gitState, currentBranch: msg.gitState.currentBranch,
          ...refreshedGitFields(mode, msg.gitState),
        },
        gitStateRequest: request ? null : state.gitStateRequest,
        filesLoading: completed ? false : state.filesLoading,
        filesRequest: completed ? null : state.filesRequest,
      };
    }
    case 'modeFiles':
      if (state.filesRequest?.type !== 'modeFiles' || state.filesRequest.id !== msg.requestId) return state;
      return { ...state, modeFiles: msg.files, filesLoading: false, filesRequest: null };
    case 'config':
      return { ...state, config: msg.config };
    case 'stateChange': {
      const starting = msg.state === 'running';
      return {
        ...state,
        logs: starting ? [] : state.logs,
        commentStatus: starting ? {} : state.commentStatus,
        commentJumpable: starting ? {} : state.commentJumpable,
        session: { state: msg.state, result: starting ? null : state.session.result, error: msg.error },
        view: STATE_TO_VIEW[msg.state],
      };
    }
    case 'logLine':
      return { ...state, logs: [...state.logs, msg.line] };
    case 'reviewDone': {
      const commentJumpable: Record<number, boolean> = {};
      msg.result.comments.forEach((_, i) => { commentJumpable[i] = true; });
      return {
        ...state,
        session: { ...state.session, result: msg.result },
        commentJumpable,
      };
    }
    case 'commentSync': {
      const commentStatus = { ...state.commentStatus };
      const commentJumpable = { ...state.commentJumpable };
      for (const c of msg.comments) {
        commentStatus[c.index] = c.status;
        if (c.jumpable !== undefined) commentJumpable[c.index] = c.jumpable;
      }
      return { ...state, commentStatus, commentJumpable };
    }
    default:
      return state;
  }
}
