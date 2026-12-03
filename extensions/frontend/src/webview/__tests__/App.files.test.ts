// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { ComponentChildren, VNode, toChildArray } from 'preact';
import { useEffect, useReducer, useState } from 'preact/hooks';
import { HostToWebview, WebviewToHost } from '../../shared/messages';
import { FileChange, ReviewMode } from '../../shared/types';
import { App } from '../App';
import { bridge } from '../bridge';
import { initialState, reducer } from '../store';
import { IdleView } from '../views/IdleView';

jest.mock('preact/hooks', () => ({
  ...jest.requireActual('preact/hooks'),
  useReducer: jest.fn(), useEffect: jest.fn(), useState: jest.fn(), useContext: () => 'en',
}));
jest.mock('../bridge', () => ({ bridge: { post: jest.fn(), onMessage: jest.fn() } }));
jest.mock('../styles/global.css', () => ({}));

type FilesRequest = Extract<WebviewToHost, { type: 'getModeFiles' }> & { requestId?: string };
type StateRequest = Extract<WebviewToHost, { type: 'getGitState' }> & { requestId?: string };

function nodes(tree: ComponentChildren): VNode<Record<string, any>>[] {
  const pending = toChildArray(tree);
  const found: VNode<Record<string, any>>[] = [];
  for (let index = 0; index < pending.length; index++) {
    const child = pending[index];
    if (typeof child !== 'object' || child === null || !('props' in child)) continue;
    const node = child as VNode<Record<string, any>>;
    found.push(node);
    pending.push(...toChildArray(node.props.children));
  }
  return found;
}

describe('comparison file-list ownership', () => {
  let state = initialState;
  let receive: (message: HostToWebview) => void;
  const changed: FileChange[] = [{ path: 'changed.ts', status: 'modified' }];

  beforeEach(() => {
    jest.clearAllMocks();
    state = initialState;
    (useReducer as jest.Mock).mockImplementation(() => [state, (action: Parameters<typeof reducer>[1]) => {
      state = reducer(state, action);
    }]);
    (bridge.onMessage as jest.Mock).mockImplementation((handler) => { receive = handler; return jest.fn(); });
    App();
    (useEffect as jest.Mock).mock.calls[0][0]();
    receive({ type: 'init', locale: 'en', gitState: initialState.gitState, config: {
      provider: 'openai', model: 'model', providers: { openai: { model: 'model', apiKey: 'saved' } }, customProviders: {},
    } });
  });

  function view() {
    return nodes(App()).find((node) => node.type === IdleView)!.props as Parameters<typeof IdleView>[0];
  }

  function request(commit: string, mode = ReviewMode.Commit): FilesRequest {
    view().onRequestModeFiles(mode, 'main', 'feature', commit);
    return (bridge.post as jest.Mock).mock.calls.at(-1)![0];
  }

  function complete(request: FilesRequest, files: FileChange[]) {
    receive({ type: 'modeFiles', mode: request.mode, requestId: request.requestId, files } as HostToWebview);
  }

  function primaryDisabled() {
    (useState as jest.Mock).mockReset();
    for (const value of [ReviewMode.Commit, '', '', 'current', '']) {
      (useState as jest.Mock).mockReturnValueOnce([value, jest.fn()]);
    }
    const button = nodes(IdleView(view())).find((node) => node.type === 'button' && node.props.class === 'primary-btn');
    return button?.props.disabled;
  }

  it.each([true, false])('keeps the current selection reviewable=%s after an older result', (reviewable) => {
    const old = request('old');
    const current = request('current');
    complete(current, reviewable ? changed : []);
    expect(primaryDisabled()).toBe(!reviewable);
    complete(old, reviewable ? [] : changed);
    expect(view().modeFiles).toEqual(reviewable ? changed : []);
    expect(primaryDisabled()).toBe(!reviewable);
  });

  it('does not finish loading a commit when an old branch comparison completes', () => {
    const old = request('', ReviewMode.Branch);
    const current = request('current');
    complete(old, changed);
    expect(view().filesLoading).toBe(true);
    expect(view().modeFiles).toEqual([]);
    complete(current, changed);
    expect(view().filesLoading).toBe(false);
    expect(primaryDisabled()).toBe(false);
  });

  it('keeps comparison loading while workspace watcher updates arrive', () => {
    complete(request('old'), changed);
    const current = request('current');
    const gitState = { ...initialState.gitState, workspaceFiles: [{ path: 'workspace.ts', status: 'added' as const }] };
    receive({ type: 'gitState', gitState });
    expect(view().gitState.workspaceFiles).toEqual(gitState.workspaceFiles);
    expect(view().filesLoading).toBe(true);
    expect(view().modeFiles).toEqual([]);
    complete(current, []);
    expect(primaryDisabled()).toBe(true);
  });

  it('does not finish a comparison when the mode metadata request completes', () => {
    view().onModeChange(ReviewMode.Commit);
    const metadata: StateRequest = (bridge.post as jest.Mock).mock.calls.at(-1)![0];
    const current = request('current');
    receive({ type: 'gitState', requestId: metadata.requestId, gitState: initialState.gitState } as HostToWebview);
    expect(view().filesLoading).toBe(true);
    complete(current, changed);
    expect(primaryDisabled()).toBe(false);
  });

  it('waits for the workspace request after leaving a comparison', () => {
    const old = request('old');
    view().onModeChange(ReviewMode.Workspace);
    const workspace: StateRequest = (bridge.post as jest.Mock).mock.calls.at(-1)![0];
    complete(old, changed);
    expect(view().filesLoading).toBe(true);
    receive({ type: 'gitState', requestId: workspace.requestId, gitState: initialState.gitState } as HostToWebview);
    expect(view().filesLoading).toBe(false);
    expect(view().modeFiles).toEqual([]);
  });

  it('ignores an uncorrelated result and a duplicate completion', () => {
    const current = request('current');
    receive({ type: 'modeFiles', mode: ReviewMode.Commit, files: [] });
    expect(view().filesLoading).toBe(true);
    complete(current, changed);
    complete(current, []);
    expect(view().modeFiles).toEqual(changed);
  });

  it('keeps unsolicited workspace refreshes working when no comparison is pending', () => {
    const gitState = { ...initialState.gitState, workspaceFiles: changed };
    receive({ type: 'gitState', gitState });
    expect(view().gitState).toEqual(gitState);
    expect(view().filesLoading).toBe(false);
  });

  it('keeps fresh workspace files when older mode metadata arrives after returning to Workspace', () => {
    view().onModeChange(ReviewMode.Branch);
    const old: StateRequest = (bridge.post as jest.Mock).mock.calls.at(-1)![0];
    view().onModeChange(ReviewMode.Workspace);
    const current: StateRequest = (bridge.post as jest.Mock).mock.calls.at(-1)![0];
    receive({ type: 'gitState', requestId: current.requestId, gitState: { ...initialState.gitState, workspaceFiles: changed } });
    receive({ type: 'gitState', requestId: old.requestId, gitState: initialState.gitState });
    expect(view().gitState.workspaceFiles).toEqual(changed);
    expect(view().filesLoading).toBe(false);
  });

  it('still accepts current branch metadata while its comparison is pending', () => {
    view().onModeChange(ReviewMode.Branch);
    const metadata: StateRequest = (bridge.post as jest.Mock).mock.calls.at(-1)![0];
    const current = request('', ReviewMode.Branch);
    receive({ type: 'gitState', requestId: metadata.requestId, gitState: { ...initialState.gitState, branches: ['main', 'feature'] } });
    expect(view().gitState.branches).toEqual(['main', 'feature']);
    expect(view().filesLoading).toBe(true);
    complete(current, changed);
    expect(view().filesLoading).toBe(false);
  });

  it('does not replace mode metadata with a workspace watcher snapshot', () => {
    view().onModeChange(ReviewMode.Branch);
    const metadata: StateRequest = (bridge.post as jest.Mock).mock.calls.at(-1)![0];
    receive({ type: 'gitState', requestId: metadata.requestId, gitState: { ...initialState.gitState, branches: ['main', 'feature'] } });
    request('', ReviewMode.Branch);
    receive({ type: 'gitState', gitState: { ...initialState.gitState, workspaceFiles: changed } });
    expect(view().gitState.branches).toEqual(['main', 'feature']);
    expect(view().gitState.workspaceFiles).toEqual(changed);
    expect(view().filesLoading).toBe(true);
  });

  it('clears the comparison list on initialization', () => {
    complete(request('old'), changed);
    receive({ type: 'init', locale: 'en', config: null, gitState: initialState.gitState });
    expect(view().modeFiles).toEqual([]);
  });
});
