// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import * as vscode from 'vscode';
import { CliResult, LogLine, ReviewMode } from '@shared/types';
import { CliService } from '../../services/CliService';
import { ConfigService } from '../../services/ConfigService';
import { GitService } from '../../services/GitService';
import { CommentProvider } from '../CommentProvider';
import { SidebarProvider } from '../SidebarProvider';

it('ignores late events from a cancelled review after a new review starts', async () => {
  const runs: Array<{ resolve: (value: CliResult) => void; log: (line: LogLine) => void }> = [];
  const cli = {
    review: jest.fn((_opts, _cwd, log) => new Promise<CliResult>((resolve) => runs.push({ resolve, log }))),
    cancel: jest.fn(),
  };
  const comments = { onSync: jest.fn(), show: jest.fn(), clear: jest.fn() };
  const sidebar = new SidebarProvider(
    vscode.Uri.file('/extension'), cli as unknown as CliService,
    {} as ConfigService, {} as GitService, comments as unknown as CommentProvider,
  );
  const postMessage = jest.fn();
  (sidebar as any).view = { webview: { postMessage } };
  const start = () => (sidebar as any).handle({ type: 'startReview', options: { mode: ReviewMode.Workspace } });
  const oldRun = start();
  await (sidebar as any).handle({ type: 'cancelReview' });
  const newRun = start();
  expect(cli.cancel).toHaveBeenCalledTimes(1);
  expect(postMessage).toHaveBeenLastCalledWith({ type: 'stateChange', state: 'running', error: undefined });
  postMessage.mockClear();

  runs[0].log({ text: 'old review cleanup', level: 'info' });
  runs[0].resolve({ status: 'success', comments: [] });
  await oldRun;
  const lateMessages = [...postMessage.mock.calls];

  runs[1].log({ text: 'new review progress', level: 'info' });
  runs[1].resolve({ status: 'success', comments: [] });
  await newRun;
  expect(lateMessages).toEqual([]);
  expect(postMessage).toHaveBeenCalledWith({ type: 'logLine', line: { text: 'new review progress', level: 'info' } });
  expect(postMessage).toHaveBeenCalledWith({ type: 'stateChange', state: 'empty', error: undefined });
  expect(postMessage).toHaveBeenLastCalledWith({ type: 'reviewDone', result: { status: 'success', comments: [] } });
});
