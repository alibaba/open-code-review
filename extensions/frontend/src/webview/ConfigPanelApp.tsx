// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { I18nContext, resolveLocale } from './I18nProvider';
import { useCallback, useEffect, useReducer } from 'preact/hooks';
import { bridge } from './bridge';
import { ConfigView } from './views/ConfigView';
import { configPanelInitialState, configPanelReducer } from './configStore';
import './styles/global.css';

function runEnvCheck(dispatch: (action: { type: 'checkingEnv' }) => void): void {
  dispatch({ type: 'checkingEnv' });
  bridge.post({ type: 'checkEnvironment' });
}

export function ConfigPanelApp() {
  const [state, dispatch] = useReducer(configPanelReducer, configPanelInitialState);
  const clearConnTest = useCallback(() => dispatch({ type: 'clearConnTest' }), []);

  useEffect(() => {
    const unsub = bridge.onMessage((msg) => dispatch(msg));
    bridge.post({ type: 'readyConfigPanel' });
    return unsub;
  }, []);

  useEffect(() => {
    if (state.skipEnvCheck) return;
    if (state.envCheck !== null) return;
    if (state.cliStatus === 'checking') return;
    runEnvCheck(dispatch);
  }, [state.envCheck, state.cliStatus, state.skipEnvCheck]);

  useEffect(() => {
    if (!state.copyHint) return;
    const t = setTimeout(() => dispatch({ type: 'clearCopyHint' }), 2000);
    return () => clearTimeout(t);
  }, [state.copyHint]);

  useEffect(() => {
    if (!state.errorHint) return;
    const t = setTimeout(() => dispatch({ type: 'clearErrorHint' }), 5000);
    return () => clearTimeout(t);
  }, [state.errorHint]);

  return (
    <I18nContext.Provider value={resolveLocale(state.locale)}>
    <div class="config-panel-root">
      {state.copyHint && <div class="config-toast">{state.copyHint}</div>}
      {state.errorHint && <div class="config-toast error">{state.errorHint}</div>}
      <ConfigView
        layout="panel"
        panelFocus={state.panelFocus}
        skipEnvCheck={state.skipEnvCheck}
        config={state.config}
        cliStatus={state.cliStatus}
        envCheck={state.envCheck}
        installing={state.installing}
        installLogs={state.installLogs}
        connTest={state.connTest}
        onInstall={() => { dispatch({ type: 'installingCli' }); bridge.post({ type: 'installCli' }); }}
        onCheckCli={() => runEnvCheck(dispatch)}
        onCheckEnv={() => runEnvCheck(dispatch)}
        onCopy={(text) => bridge.post({ type: 'copyToClipboard', text })}
        onTest={(entries) => {
          // Include a random component so a result from a disposed webview cannot
          // match a new request after the panel is reopened.
          const requestId = Array.from(crypto.getRandomValues(new Uint32Array(4))).join('-');
          dispatch({ type: 'testingConn', requestId });
          bridge.post({ type: 'testConnection', entries, requestId });
        }}
        onSave={(entries) => { clearConnTest(); bridge.post({ type: 'setConfigBatch', entries }); }}
        onClearConnTest={clearConnTest}
        onDeleteCustomProvider={(name) => { clearConnTest(); bridge.post({ type: 'deleteCustomProvider', name }); }}
        onActivateCustomProvider={(name) => { clearConnTest(); bridge.post({ type: 'activateCustomProvider', name }); }}
        onClose={() => bridge.post({ type: 'closeConfigPanel' })}
      />
    </div>
    </I18nContext.Provider>
  );
}
