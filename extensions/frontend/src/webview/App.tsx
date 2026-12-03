// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { I18nContext, resolveLocale } from './I18nProvider';
import { useEffect, useReducer } from 'preact/hooks';
import { reducer, initialState } from './store';
import { bridge } from './bridge';
import { isConfigReady } from '../shared/configUtils';
import { CliRunOptions, FileChange, ReviewMode } from '../shared/types';
import { IdleView } from './views/IdleView';
import { RunningView } from './views/RunningView';
import { DoneView } from './views/DoneView';
import { EmptyView } from './views/EmptyView';
import { CancelledView } from './views/CancelledView';
import { FailedView } from './views/FailedView';
import './styles/global.css';

export function App() {
  const [state, dispatch] = useReducer(reducer, initialState);

  useEffect(() => {
    const unsub = bridge.onMessage((msg) => dispatch(msg));
    bridge.post({ type: 'ready' });
    return unsub;
  }, []);

  const result = state.session.result;
  const partialFailure = state.view === 'failed' && !!result?.executionError;
  const configured = isConfigReady(state.config);
  const start = (options: CliRunOptions) => {
    dispatch({ type: 'startReview', mode: options.mode });
    bridge.post({ type: 'startReview', options });
  };
  const beginFilesRequest = (type: 'gitState' | 'modeFiles', mode: ReviewMode) => {
    const requestId = Array.from(crypto.getRandomValues(new Uint32Array(4))).join('-');
    dispatch({ type: 'filesLoading', request: { type, id: requestId, mode } });
    return requestId;
  };
  const onModeChange = (mode: ReviewMode) => {
    const requestId = beginFilesRequest('gitState', mode);
    bridge.post({ type: 'getGitState', mode, requestId });
  };
  const requestModeFiles = (mode: ReviewMode, from?: string, to?: string, commit?: string) => {
    const requestId = beginFilesRequest('modeFiles', mode);
    bridge.post({ type: 'getModeFiles', mode, from, to, commit, requestId });
  };
  const openFile = (file: FileChange, mode: ReviewMode, from?: string, to?: string, commit?: string) => {
    bridge.post({ type: 'openFileDiff', path: file.path, status: file.status, mode, from, to, commit });
  };

  return (
    <I18nContext.Provider value={resolveLocale(state.locale)}>
      <div class="ocr-root">
        <div class="action-region">
          <IdleView gitState={state.gitState} modeFiles={state.modeFiles} filesLoading={state.filesLoading}
            configured={configured} onModeChange={onModeChange} onRequestModeFiles={requestModeFiles}
            onOpenFile={openFile} onStart={start} onOpenConfig={() => bridge.post({ type: 'openConfigPanel' })}
            onOpenCustomProviders={() => bridge.post({
              type: 'openConfigPanel',
              focus: { step: 2, tab: 'custom', customView: 'list' },
            })}
            running={state.view === 'running'} />

          {state.view !== 'idle' && (
            <div class="result-region">
              {state.view === 'running' && <RunningView logs={state.logs} onCancel={() => bridge.post({ type: 'cancelReview' })} />}
              {state.view === 'failed' && <FailedView error={state.session.error} partial={partialFailure} logs={state.logs}
                onRetry={() => start({ mode: ReviewMode.Workspace })} />}
              {(state.view === 'done' || partialFailure) && result && (
                <DoneView result={result} commentStatus={state.commentStatus}
                  commentJumpable={state.commentJumpable} logs={partialFailure ? [] : state.logs}
                  onOpen={(i) => bridge.post({ type: 'jumpToComment', index: i })}
                  onAction={(i, action) => bridge.post({ type: 'commentAction', index: i, action })} />
              )}
              {state.view === 'empty' && <EmptyView logs={state.logs} />}
              {state.view === 'cancelled' && <CancelledView />}
            </div>
          )}
        </div>
      </div>
    </I18nContext.Provider>
  );
}
