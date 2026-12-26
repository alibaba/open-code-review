// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import React from 'react';
import { createPortal } from 'react-dom';
import type { CopyNotice } from '../hooks/useCopyToast';
import { useTranslation } from '../i18n';

export default function CopyToast({ toast }: { toast: CopyNotice | null }) {
  const { t } = useTranslation();
  return createPortal(
    <div role="status" aria-atomic="true" className="pointer-events-none fixed left-1/2 top-[88px] z-[9999] -translate-x-1/2">
      {toast && (
        <div key={toast.id} className="rounded-md border border-white/20 bg-white/10 px-3.5 py-[5px] text-xs text-white/85 backdrop-blur-sm">
          {t(toast.copied ? 'common.copied' : 'common.copyFailed')}
        </div>
      )}
    </div>,
    document.body,
  );
}
