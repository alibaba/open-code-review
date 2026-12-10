// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { useCallback, useEffect, useState } from 'react';
import { copyText } from '../utils/copyText';

export function useCopyToast(duration = 1200) {
  const [toastVisible, setToastVisible] = useState(false);

  const handleCopy = useCallback(async (text: string) => {
    if (await copyText(text)) setToastVisible(true);
  }, []);

  useEffect(() => {
    if (!toastVisible) return;
    const timer = setTimeout(() => setToastVisible(false), duration);
    return () => clearTimeout(timer);
  }, [toastVisible, duration]);

  return { toastVisible, handleCopy };
}
