// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { useCallback, useEffect, useState } from 'react';
import { copyText } from '../utils/copyText';

export interface CopyNotice {
  id: number;
  copied: boolean;
}

export function useCopyToast() {
  const [toast, setToast] = useState<CopyNotice | null>(null);

  const handleCopy = useCallback(async (text: string) => {
    const copied = await copyText(text);
    setToast(previous => ({ id: (previous?.id ?? 0) + 1, copied }));
  }, []);

  useEffect(() => {
    if (!toast) return;
    const timer = setTimeout(() => setToast(current => current === toast ? null : current), 1200);
    return () => clearTimeout(timer);
  }, [toast]);

  return { toast, handleCopy };
}
