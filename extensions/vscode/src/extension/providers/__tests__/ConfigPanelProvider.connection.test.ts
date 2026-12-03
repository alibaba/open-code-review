// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import * as vscode from 'vscode';
import { WebviewToHost } from '@shared/messages';
import { ConfigPanelProvider } from '../ConfigPanelProvider';
import { CliService } from '../../services/CliService';
import { ConfigService } from '../../services/ConfigService';

jest.mock('vscode', () => ({
  env: { language: 'en' },
  ViewColumn: { One: 1 },
  ThemeIcon: class {},
  Uri: { joinPath: jest.fn() },
  window: { createWebviewPanel: jest.fn() },
}), { virtual: true });

function deferred() {
  let resolve!: (result: { ok: boolean; message?: string }) => void;
  const promise = new Promise<{ ok: boolean; message?: string }>((done) => { resolve = done; });
  return { promise, resolve };
}

it('preserves each request ID when draft tests finish out of order', async () => {
  const first = deferred();
  const second = deferred();
  const legacy = deferred();
  const testWithEntries = jest.fn().mockReturnValueOnce(first.promise).mockReturnValueOnce(second.promise).mockReturnValueOnce(legacy.promise);
  let receive!: (msg: WebviewToHost) => void;
  const postMessage = jest.fn();
  const panel = {
    webview: {
      postMessage, asWebviewUri: () => 'script.js', cspSource: 'test',
      onDidReceiveMessage: (handler: typeof receive) => { receive = handler; return { dispose: jest.fn() }; },
    },
    onDidDispose: jest.fn(), dispose: jest.fn(),
  };
  (vscode.window.createWebviewPanel as jest.Mock).mockReturnValue(panel);
  const provider = new ConfigPanelProvider({} as vscode.Uri, {} as CliService, { testWithEntries } as unknown as ConfigService, jest.fn());
  provider.open();
  receive({ type: 'testConnection', requestId: 'first', entries: [{ key: 'model', value: 'original' }] } as WebviewToHost);
  receive({ type: 'testConnection', requestId: 'second', entries: [{ key: 'model', value: 'edited' }] } as WebviewToHost);
  second.resolve({ ok: false, message: 'Invalid edited key' });
  await new Promise(setImmediate);
  first.resolve({ ok: true });
  await new Promise(setImmediate);
  expect(postMessage.mock.calls.map(([message]) => message)).toEqual([
    { type: 'connectionResult', requestId: 'second', ok: false, message: 'Invalid edited key' },
    { type: 'connectionResult', requestId: 'first', ok: true },
  ]);
  expect(testWithEntries.mock.calls).toEqual([
    [[{ key: 'model', value: 'original' }]], [[{ key: 'model', value: 'edited' }]],
  ]);

  receive({ type: 'testConnection', entries: [] });
  legacy.resolve({ ok: true });
  await new Promise(setImmediate);
  expect(postMessage).toHaveBeenLastCalledWith({ type: 'connectionResult', ok: true, message: undefined, requestId: undefined });
  provider.dispose();
});
