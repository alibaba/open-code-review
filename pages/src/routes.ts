// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import type { QuickStartMode } from './content/docs/quickstart';

export const QUICK_START_DOC_PATH = '/docs/quickstart';

export function quickStartHref(mode: QuickStartMode) {
  return `${QUICK_START_DOC_PATH}?mode=${mode}`;
}
