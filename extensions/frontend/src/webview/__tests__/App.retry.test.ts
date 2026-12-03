// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { ComponentChildren, ComponentType, VNode, toChildArray } from 'preact';
import { useReducer } from 'preact/hooks';
import { CliRunOptions, ReviewMode } from '../../shared/types';
import { HostToWebview } from '../../shared/messages';
import { App } from '../App';
import { bridge } from '../bridge';
import { initialState, reducer } from '../store';
import { FailedView } from '../views/FailedView';
import { IdleView } from '../views/IdleView';

jest.mock('preact/hooks', () => ({
  ...jest.requireActual('preact/hooks'),
  useReducer: jest.fn(),
  useEffect: jest.fn(),
}));
jest.mock('../bridge', () => ({ bridge: { post: jest.fn(), onMessage: jest.fn() } }));
jest.mock('../styles/global.css', () => ({}));

function findProps<P>(tree: ComponentChildren, component: ComponentType<P>): P {
  const nodes = toChildArray(tree);
  for (let index = 0; index < nodes.length; index++) {
    const child = nodes[index];
    if (typeof child !== 'object' || child === null || !('props' in child)) continue;
    const node = child as VNode<P & { children?: ComponentChildren }>;
    if (node.type === component) return node.props;
    nodes.push(...toChildArray(node.props.children));
  }
  throw new Error(`Component ${component.name} was not rendered`);
}

describe('App retry request', () => {
  let state = initialState;

  beforeEach(() => {
    jest.clearAllMocks();
    state = initialState;
    (useReducer as jest.Mock).mockImplementation(() => [state, (action: Parameters<typeof reducer>[1]) => {
      state = reducer(state, action);
    }]);
  });

  function receive(message: HostToWebview) {
    state = reducer(state, message);
  }

  function fail() {
    receive({ type: 'stateChange', state: 'running' });
    receive({ type: 'stateChange', state: 'failed', error: 'LLM request failed' });
  }

  const cases: [string, CliRunOptions][] = [
    ['branch', { mode: ReviewMode.Branch, from: 'main', to: 'feature', customPrompt: 'Check the public API.', concurrency: 2 }],
    ['commit', { mode: ReviewMode.Commit, commit: 'a123456', customPrompt: 'Check the migration.', concurrency: 3 }],
    ['workspace with options', { mode: ReviewMode.Workspace, customPrompt: 'Check cancellation.', concurrency: 4 }],
    ['workspace defaults', { mode: ReviewMode.Workspace }],
  ];

  it.each(cases)('retries the original %s request after failure', (_name, options) => {
    findProps(App(), IdleView).onStart(options);
    expect(bridge.post).toHaveBeenLastCalledWith({ type: 'startReview', options });
    fail();

    findProps(App(), FailedView).onRetry();

    expect(bridge.post).toHaveBeenLastCalledWith({ type: 'startReview', options });
  });

  it('keeps the failed target when the setup selection changes', () => {
    const options: CliRunOptions = { mode: ReviewMode.Branch, from: 'release', to: 'fix', customPrompt: 'Check compatibility.' };
    findProps(App(), IdleView).onStart(options);
    fail();
    const setup = findProps(App(), IdleView);
    setup.onModeChange(ReviewMode.Commit);
    setup.onRequestModeFiles(ReviewMode.Commit, undefined, undefined, 'b765432');

    findProps(App(), FailedView).onRetry();

    expect(bridge.post).toHaveBeenLastCalledWith({ type: 'startReview', options });
  });

  it('replaces the retry target after a new review starts', () => {
    findProps(App(), IdleView).onStart({ mode: ReviewMode.Commit, commit: 'a123456' });
    fail();
    const options: CliRunOptions = { mode: ReviewMode.Branch, from: 'main', to: 'release', concurrency: 5 };
    findProps(App(), IdleView).onStart(options);
    fail();

    findProps(App(), FailedView).onRetry();

    expect(bridge.post).toHaveBeenLastCalledWith({ type: 'startReview', options });
  });

  it('takes a snapshot of the submitted options', () => {
    const options: CliRunOptions = { mode: ReviewMode.Commit, commit: 'a123456', customPrompt: 'Original background.' };
    const expected = { ...options };
    findProps(App(), IdleView).onStart(options);
    options.commit = 'b765432';
    options.customPrompt = 'Edited background.';
    fail();

    findProps(App(), FailedView).onRetry();

    expect(bridge.post).toHaveBeenLastCalledWith({ type: 'startReview', options: expected });
  });

  it('keeps the target after a partial result reports an execution error', () => {
    const options: CliRunOptions = { mode: ReviewMode.Commit, commit: 'a123456', customPrompt: 'Check the migration.' };
    findProps(App(), IdleView).onStart(options);
    fail();
    receive({ type: 'reviewDone', result: {
      status: 'partial', comments: [], warnings: [], executionError: 'One file review failed',
    } });

    const failed = findProps(App(), FailedView);
    expect(failed.partial).toBe(true);
    failed.onRetry();

    expect(bridge.post).toHaveBeenLastCalledWith({ type: 'startReview', options });
  });

  it('keeps the submitted target through an initialization message', () => {
    const options: CliRunOptions = { mode: ReviewMode.Branch, from: 'main', to: 'feature', concurrency: 2 };
    findProps(App(), IdleView).onStart(options);
    receive({ type: 'init', config: null, gitState: initialState.gitState, locale: 'en' });
    fail();

    findProps(App(), FailedView).onRetry();

    expect(bridge.post).toHaveBeenLastCalledWith({ type: 'startReview', options });
  });

  it('preserves the workspace fallback when no request was submitted by this App', () => {
    fail();

    findProps(App(), FailedView).onRetry();

    expect(bridge.post).toHaveBeenLastCalledWith({ type: 'startReview', options: { mode: ReviewMode.Workspace } });
  });
});
