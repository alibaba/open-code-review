// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import {
  CliResult, CliRunOptions, CommentSyncState, EnvCheckResult, FileChange, GitState, LogLine,
  OcrConfig, ReviewMode, ReviewState,
} from './types';
import { ConfigPanelFocus } from './configUtils';
import { SupportedLocale } from './i18n';

export type WebviewToHost =
  | { type: 'ready' }
  | { type: 'readyConfigPanel' }
  | { type: 'openConfigPanel'; focus?: ConfigPanelFocus }
  | { type: 'deleteCustomProvider'; name: string }
  | { type: 'activateCustomProvider'; name: string }
  | { type: 'closeConfigPanel' }
  | { type: 'getGitState'; mode: ReviewMode }
  // VS Code opens the folder picker. Cancelling it leaves the current selection intact.
  | { type: 'selectWorkspace' }
  | { type: 'getModeFiles'; mode: ReviewMode; from?: string; to?: string; commit?: string }
  | { type: 'openFileDiff'; path: string; status: FileChange['status']; mode: ReviewMode; from?: string; to?: string; commit?: string }
  | { type: 'startReview'; options: CliRunOptions }
  | { type: 'cancelReview' }
  | { type: 'getConfig' }
  | { type: 'setConfig'; key: string; value: string }
  | { type: 'setConfigBatch'; entries: { key: string; value: string }[] }
  | { type: 'testConnection'; entries: { key: string; value: string }[] }
  | { type: 'checkCli' }
  | { type: 'checkEnvironment' }
  | { type: 'installCli' }
  | { type: 'copyToClipboard'; text: string }
  | { type: 'jumpToComment'; index: number }
  | { type: 'commentAction'; index: number; action: 'apply' | 'discard' | 'falsePositive' };

export type HostToWebview =
  | { type: 'init'; config: OcrConfig | null; gitState: GitState; locale: SupportedLocale }
  // Refreshes preserve the current review. A folder change resets all project-specific state.
  | { type: 'gitState'; gitState: GitState }
  | { type: 'workspaceChanged'; gitState: GitState & { workspaceFolder: NonNullable<GitState['workspaceFolder']> } }
  | { type: 'modeFiles'; mode: ReviewMode; files: FileChange[] }
  | { type: 'logLine'; line: LogLine }
  | { type: 'stateChange'; state: ReviewState; error?: string }
  | { type: 'reviewDone'; result: CliResult }
  | { type: 'config'; config: OcrConfig | null }
  | { type: 'commentSync'; comments: CommentSyncState[] };

export type ConfigPanelHostToWebview =
  | { type: 'configPanelInit'; config: OcrConfig | null; focus?: ConfigPanelFocus | null; env?: EnvCheckResult | null; skipEnvCheck?: boolean; locale: SupportedLocale }
  | { type: 'configPanelFocus'; focus?: ConfigPanelFocus | null }
  | { type: 'config'; config: OcrConfig | null }
  | { type: 'connectionResult'; ok: boolean; message?: string }
  | { type: 'cliStatus'; installed: boolean }
  | { type: 'environmentResult'; env: EnvCheckResult }
  | { type: 'copyDone' }
  | { type: 'panelError'; message: string }
  | { type: 'installLog'; line: LogLine }
  | { type: 'installDone'; ok: boolean };
