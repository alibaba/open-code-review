// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { ComponentChildren, VNode, toChildArray } from 'preact';
import { useEffect, useReducer } from 'preact/hooks';
import { ConfigPanelHostToWebview, WebviewToHost } from '../../shared/messages';
import { ConfigPanelApp } from '../ConfigPanelApp';
import { bridge } from '../bridge';
import { configPanelInitialState, configPanelReducer } from '../configStore';
import { ConfigView } from '../views/ConfigView';
import { PasswordInput } from '../components/PasswordInput';
import { Select } from '../components/Select';

jest.mock('preact/hooks', () => ({
  ...jest.requireActual('preact/hooks'),
  useReducer: jest.fn(),
  useEffect: jest.fn(),
  useCallback: (callback: unknown) => callback,
  useMemo: (factory: () => unknown) => factory(),
  useState: (value: unknown) => [value, jest.fn()],
  useContext: () => 'en',
}));
jest.mock('../bridge', () => ({ bridge: { post: jest.fn(), onMessage: jest.fn() } }));
jest.mock('../styles/global.css', () => ({}));

type TestRequest = Extract<WebviewToHost, { type: 'testConnection' }> & { requestId?: string };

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

function renderNamed(tree: ComponentChildren, name: string): ComponentChildren {
  const node = nodes(tree).find((candidate) => typeof candidate.type === 'function' && candidate.type.name === name);
  if (!node || typeof node.type !== 'function') throw new Error(`Missing component ${name}`);
  return (node.type as (props: unknown) => ComponentChildren)(node.props);
}

describe('configuration connection-test ownership', () => {
  let state = configPanelInitialState;
  let receive: (message: ConfigPanelHostToWebview) => void;

  beforeEach(() => {
    jest.clearAllMocks();
    state = configPanelInitialState;
    (useReducer as jest.Mock).mockImplementation(() => [state, (action: Parameters<typeof configPanelReducer>[1]) => {
      state = configPanelReducer(state, action);
    }]);
    (bridge.onMessage as jest.Mock).mockImplementation((handler) => { receive = handler; return jest.fn(); });
    ConfigPanelApp();
    (useEffect as jest.Mock).mock.calls[0][0]();
  });

  function view() {
    return nodes(ConfigPanelApp()).find((node) => node.type === ConfigView)!.props as Parameters<typeof ConfigView>[0];
  }

  function testConnection(value: string): TestRequest {
    view().onTest([{ key: 'model', value }]);
    return (bridge.post as jest.Mock).mock.calls.at(-1)![0];
  }

  function complete(request: TestRequest, ok: boolean) {
    receive({ type: 'connectionResult', requestId: request.requestId, ok, message: ok ? undefined : 'Connection failed' } as ConfigPanelHostToWebview);
  }

  it.each([true, false])('shows the current result with ok=%s', (ok) => {
    complete(testConnection('current'), ok);
    expect(view().connTest.status).toBe(ok ? 'ok' : 'fail');
  });

  it('ignores a completion after the draft was cleared', () => {
    const request = testConnection('original');
    view().onClearConnTest?.();
    complete(request, true);
    expect(view().connTest.status).toBe('idle');
  });

  it.each([true, false])('keeps the newer result when an older test completes with ok=%s', (oldOK) => {
    const old = testConnection('original');
    view().onClearConnTest?.();
    const current = testConnection('edited');
    complete(current, !oldOK);
    complete(old, oldOK);
    expect(view().connTest.status).toBe(oldOK ? 'fail' : 'ok');
  });

  it('keeps testing while an older request completes', () => {
    const old = testConnection('original');
    view().onClearConnTest?.();
    const current = testConnection('edited');
    complete(old, true);
    expect(view().connTest.status).toBe('testing');
    complete(current, true);
    expect(view().connTest.status).toBe('ok');
    expect(old.requestId).toEqual(expect.any(String));
    expect(current.requestId).not.toBe(old.requestId);
  });

  it('does not accept an uncorrelated or duplicate result', () => {
    const request = testConnection('current');
    receive({ type: 'connectionResult', ok: true });
    expect(view().connTest.status).toBe('testing');
    complete(request, false);
    complete(request, true);
    expect(view().connTest.status).toBe('fail');
  });

  it.each<ConfigPanelHostToWebview>([
    { type: 'configPanelInit', config: null, locale: 'en' },
    { type: 'configPanelFocus', focus: { step: 2, tab: 'custom' } },
    { type: 'config', config: null },
  ])('invalidates the pending test on $type', (message) => {
    const request = testConnection('original');
    receive(message);
    complete(request, true);
    expect(view().connTest.status).toBe('idle');
  });

  it.each(['onDeleteCustomProvider', 'onActivateCustomProvider'] as const)('invalidates before %s completes', (action) => {
    const request = testConnection('original');
    view()[action]?.('custom');
    complete(request, true);
    expect(view().connTest.status).toBe('idle');
  });

  it('invalidates before saving the configuration', () => {
    const request = testConnection('original');
    view().onSave([{ key: 'model', value: 'original' }]);
    complete(request, true);
    expect(view().connTest.status).toBe('idle');
  });

  it('invalidates when switching provider tabs', () => {
    receive({ type: 'configPanelInit', locale: 'en', config: null, focus: { step: 2, tab: 'official' } });
    const request = testConnection('original');
    const step = renderNamed(ConfigView(view()), 'ProviderStep');
    nodes(step).find((node) => node.type === 'button' && node.key === 'custom')!.props.onClick();
    complete(request, true);
    expect(view().connTest.status).toBe('idle');
  });

  it('does not reuse a request ID after the panel is recreated', () => {
    const old = testConnection('original');
    state = configPanelInitialState;
    const current = testConnection('edited');
    complete(old, true);
    expect(view().connTest.status).toBe('testing');
    complete(current, false);
    expect(view().connTest.status).toBe('fail');
    expect(current.requestId).not.toBe(old.requestId);
  });

  const fields: [string, 'official' | 'custom', number][] = [
    ['provider', 'official', 0], ['model selection', 'official', 1],
    ['custom model', 'official', 2], ['official key', 'official', 3],
    ['custom name', 'custom', 0], ['protocol', 'custom', 1], ['URL', 'custom', 2],
    ['custom model', 'custom', 3], ['model list', 'custom', 4],
    ['custom key', 'custom', 5], ['auth header', 'custom', 6],
  ];

  it.each(fields)('invalidates success when editing %s in the %s form', (_name, tab, index) => {
    receive({ type: 'configPanelInit', locale: 'en', focus: { step: 2, tab, customView: 'form' }, config: {
      provider: 'openai', model: 'custom-model', providers: { openai: { model: 'custom-model', apiKey: 'saved' } }, customProviders: {},
    } });
    complete(testConnection('original'), true);
    expect(view().connTest.status).toBe('ok');
    const step = renderNamed(ConfigView(view()), 'ProviderStep');
    const form = renderNamed(step, tab === 'official' ? 'OfficialForm' : 'CustomForm');
    const inputs = nodes(form).filter((node) => node.type === 'input' || node.type === Select || node.type === PasswordInput);
    expect(inputs).toHaveLength(tab === 'official' ? 4 : 7);
    const input = inputs[index];
    if (input.type === 'input') input.props.onInput({ target: { value: 'edited' } });
    else if (input.type === Select) input.props.onChange('anthropic');
    else input.props.onInput('edited');
    expect(view().connTest.status).toBe('idle');
  });
});
