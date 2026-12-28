// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { marked } from 'marked';
import { it, expect } from 'vitest';
import { extractHeadingInfo } from '../../utils/headingId';
import { getDocContent, loadLanguageContent } from './index';
import { docHref, docOrder, isDocSlug } from './navigation';

it.each(['en', 'zh', 'ja', 'ko', 'ru', 'tr', 'pt', 'id'] as const)('resolves internal pages and anchors in %s', async language => {
  const loaded = { language, docs: await loadLanguageContent(language) };
  const errors: string[] = [];
  for (const slug of docOrder) {
    const body = getDocContent(slug, loaded);
    marked.walkTokens(marked.lexer(body), token => {
      if (token.type !== 'link' || /^https?:/.test(token.href)) return;
      const [path, hash] = docHref(token.href).split('#');
      const target = path ? path.replace(/^\/docs\//, '').split('?')[0] : slug;
      if (!isDocSlug(target)) {
        errors.push(`${slug}: ${token.href}`);
        return;
      }
      if (!hash) return;
      const headings = extractHeadingInfo(getDocContent(target, loaded));
      if (!headings.some(h => h.id === decodeURIComponent(hash))) {
        errors.push(`${slug}: ${token.href}`);
      }
    });
  }
  expect(errors).toEqual([]);
});
