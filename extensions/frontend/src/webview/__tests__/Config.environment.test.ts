// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { h } from 'preact';
import { renderToString } from 'preact-render-to-string';
import { t } from '../../shared/i18n';
import { configPanelInitialState, configPanelReducer } from '../configStore';
import { EnvSetupGuide } from '../components/EnvSetupGuide';

describe('native CLI setup readiness', () => {
  it.each([
    [false, false, true],
    [true, false, true],
    [true, true, true],
    [false, false, false],
    [true, false, false],
    [true, true, false],
  ])('uses the OCR probe with node=%s npm=%s ocr=%s', (node, npm, ocr) => {
    const env = { node: { ok: node }, npm: { ok: npm }, ocr: { ok: ocr } };
    const initialized = configPanelReducer(configPanelInitialState, {
      type: 'configPanelInit', config: null, focus: null, env, locale: 'en',
    });
    const refreshed = configPanelReducer(configPanelInitialState, { type: 'environmentResult', env });
    expect(initialized.cliStatus).toBe(ocr ? 'installed' : 'missing');
    expect(refreshed.cliStatus).toBe(initialized.cliStatus);

    const html = renderToString(h(EnvSetupGuide, {
      cliStatus: refreshed.cliStatus, envCheck: env, installing: false, installLogs: [],
      onInstall: () => {}, onCheckEnv: () => {}, onCopy: () => {}, onNext: () => {},
    }));
    expect(html.includes(t('en', 'view.config.continueProvider'))).toBe(ocr);
    expect(html.includes(t('en', 'view.env.oneClickInstall'))).toBe(!ocr && node && npm);
  });
});
