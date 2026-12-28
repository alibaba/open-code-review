// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import React from 'react';
import { useSearchParams } from 'react-router-dom';
import type { QuickStartMode } from '../content/docs/quickstart';
import { docHref } from '../content/docs/navigation';
import { useTranslation } from '../i18n';
import MarkdownRenderer from './MarkdownRenderer';

export function QuickStartTabs({ intro, mode, content }: { intro: string; mode: QuickStartMode; content: string }) {
  const { t } = useTranslation();
  const [params, setParams] = useSearchParams();
  const select = (next: QuickStartMode) => {
    const updated = new URLSearchParams(params);
    updated.set('mode', next);
    setParams(updated);
  };
  return (
    <>
      <MarkdownRenderer resolveLink={docHref} content={intro} />
      <div className="docs-tabs" role="tablist" aria-label={t('docs.sidebar.quickstart')}>
        {(['agent', 'cli'] as const).map(tab => (
          <button key={tab} role="tab" id={`quickstart-${tab}`} aria-selected={mode === tab}
            tabIndex={mode === tab ? 0 : -1} aria-controls="quickstart-panel"
            onClick={() => select(tab)}
            onKeyDown={event => {
              if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return;
              event.preventDefault();
              const next = event.key === 'Home' ? 'agent' : event.key === 'End' ? 'cli' : tab === 'agent' ? 'cli' : 'agent';
              document.getElementById(`quickstart-${next}`)?.focus();
              select(next);
            }}>
            {tab === 'agent' ? t('docs.sidebar.codingAgents') : 'CLI'}
          </button>
        ))}
      </div>
      <div id="quickstart-panel" role="tabpanel" aria-labelledby={`quickstart-${mode}`} tabIndex={0}>
        <MarkdownRenderer resolveLink={docHref} content={content} />
      </div>
    </>
  );
}
