// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { ComponentChildren, VNode, toChildArray } from 'preact';
import { useReducer } from 'preact/hooks';
import { parseConfig } from '../../../../vscode/src/extension/services/configParse';
import { applyConfigEntries } from '../../../../vscode/src/extension/services/configDraft';
import { describeActiveProvider } from '../../shared/configUtils';
import { App } from '../App';
import { bridge } from '../bridge';
import { initialState } from '../store';
import { IdleView } from '../views/IdleView';
import { ConfigView } from '../views/ConfigView';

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
jest.mock('@shared/configUtils', () => jest.requireActual('../../shared/configUtils'), { virtual: true });
jest.mock('@shared/providers', () => jest.requireActual('../../shared/providers'), { virtual: true });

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

const command = 'printf fixture-credential';
const custom = {
  provider: 'fixture',
  custom_providers: { fixture: { url: 'https://example.test', protocol: 'openai', model: 'fixture-model', api_key_cmd: command } },
};
const legacy = { llm: { url: 'https://example.test', model: 'fixture-model', auth_token_cmd: command } };

beforeEach(() => jest.clearAllMocks());

function primaryFor(raw: unknown): VNode<Record<string, any>> {
  const config = parseConfig(JSON.stringify(raw));
  (useReducer as jest.Mock).mockReturnValue([{
    ...initialState,
    config,
    filesLoading: false,
    gitState: { ...initialState.gitState, workspaceFiles: [{ path: 'source.ts', status: 'modified' }] },
  }, jest.fn()]);
  const idle = nodes(App()).find((node) => node.type === IdleView)!;
  return nodes(IdleView(idle.props as Parameters<typeof IdleView>[0])).find((node) =>
    node.type === 'button' && node.props.class.startsWith('primary-btn'))!;
}

it.each([['custom provider', custom], ['legacy endpoint', legacy]])(
  'starts a review from a saved %s using a credential command', (_label, raw) => {
    const primary = primaryFor(raw);
    expect(primary.props.disabled).toBe(false);
    primary.props.onClick();
    expect(bridge.post).toHaveBeenLastCalledWith({ type: 'startReview', options: expect.any(Object) });
    const serialized = JSON.stringify(parseConfig(JSON.stringify(raw)));
    expect(serialized).not.toContain(command);
    expect(serialized).not.toContain('_cmd');
  },
);

it.each(['', ' \t ', 42, { command }])('keeps setup required for an invalid custom command: %p', (value) => {
  primaryFor({
    ...custom, custom_providers: { fixture: { ...custom.custom_providers.fixture, api_key_cmd: value } },
  }).props.onClick();
  expect(bridge.post).toHaveBeenLastCalledWith({ type: 'openConfigPanel' });
});

it.each(['', ' \t ', 42, { command }])('keeps setup required for an invalid legacy command: %p', (value) => {
  primaryFor({ llm: { ...legacy.llm, auth_token_cmd: value } }).props.onClick();
  expect(bridge.post).toHaveBeenLastCalledWith({ type: 'openConfigPanel' });
});

it.each(['url', 'protocol', 'model'])('requires the custom %s even with a credential command', (field) => {
  primaryFor({
    ...custom, custom_providers: { fixture: { ...custom.custom_providers.fixture, [field]: '' } },
  }).props.onClick();
  expect(bridge.post).toHaveBeenLastCalledWith({ type: 'openConfigPanel' });
});

it.each([
  { ...custom, custom_providers: { fixture: { ...custom.custom_providers.fixture, api_key_cmd: '', api_key: 'fixture-key' } } },
  { llm: { ...legacy.llm, auth_token_cmd: '', auth_token: 'fixture-key' } },
])('continues to accept stored credentials', (raw) => {
  primaryFor(raw).props.onClick();
  expect(bridge.post).toHaveBeenLastCalledWith({ type: 'startReview', options: expect.any(Object) });
});

it('describes the active legacy endpoint with command credentials', () => {
  expect(describeActiveProvider(parseConfig(JSON.stringify(legacy)))).toMatchObject({
    kind: 'legacy', model: 'fixture-model',
  });
});

it('allows testing and saving an existing custom provider without replacing its command', () => {
  const onSave = jest.fn();
  const onTest = jest.fn();
  const view = ConfigView({
    layout: 'panel', config: parseConfig(JSON.stringify(custom)), cliStatus: 'installed',
    panelFocus: { step: 2, tab: 'custom', customView: 'form', customSelection: 'fixture' },
    installing: false, installLogs: [], connTest: { status: 'idle' },
    onInstall: jest.fn(), onCheckCli: jest.fn(), onTest, onSave, onClose: jest.fn(),
  });
  const form = renderNamed(renderNamed(view, 'ProviderStep'), 'CustomForm');
  const actions = nodes(renderNamed(form, 'ConnActions')).filter((node) =>
    node.type === 'button' && 'disabled' in node.props);
  expect(actions).toHaveLength(2);
  for (const action of actions) {
    expect(action.props.disabled).toBe(false);
    action.props.onClick();
  }
  for (const callback of [onSave, onTest]) {
    expect(callback).toHaveBeenCalledTimes(1);
    const entries = callback.mock.calls[0][0];
    expect(entries.some((entry: { key: string }) => entry.key.endsWith('.api_key'))).toBe(false);
    expect(applyConfigEntries(custom, entries).custom_providers?.fixture.api_key_cmd).toBe(command);
  }
});
