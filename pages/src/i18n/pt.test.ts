// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { readFileSync, readdirSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import { getDocContent, loadLanguageContent, searchDocs } from '../content/docs';
import { en } from './en';
import { pt } from './pt';
import { extractHeadingInfo } from '../utils/headingId';

const docsRoot = join(dirname(fileURLToPath(import.meta.url)), '..', 'content', 'docs');
const files = readdirSync(join(docsRoot, 'en'), { recursive: true })
  .map(String).filter(path => path.endsWith('.md'));
const placeholders = (text: string) => text.match(/\{[^{}]+\}/g)?.sort() ?? [];

describe('Brazilian Portuguese localization', () => {
  it('covers the site catalog without losing interpolation parameters', () => {
    expect(Object.keys(pt).sort()).toEqual(Object.keys(en).sort());
    for (const key of Object.keys(en) as (keyof typeof en)[]) {
      expect(pt[key].trim(), key).not.toBe('');
      expect(placeholders(pt[key]), key).toEqual(placeholders(en[key]));
    }
  });

  it('loads and searches the Portuguese requirements guide without English fallback', async () => {
    const docs = await loadLanguageContent('pt');
    const loaded = { language: 'pt' as const, docs };
    const query = 'critérios de aceitação';
    expect(getDocContent('reviewing-requirements', loaded)).toContain(query);
    expect(searchDocs(query, loaded)).toContainEqual({
      slug: 'reviewing-requirements',
      title: pt['docs.sidebar.reviewingRequirements'],
      snippet: expect.stringContaining(query),
    });
  });

  it.each(files)('translates %s with all source sections and stable anchors', path => {
    const source = readFileSync(join(docsRoot, 'en', path), 'utf8').replace(/^---[\s\S]*?---\s*/, '');
    const translated = readFileSync(join(docsRoot, 'pt', path), 'utf8').replace(/^---[\s\S]*?---\s*/, '');
    expect(translated).not.toBe(source);
    expect(extractHeadingInfo(translated).map(({ id, level }) => ({ id, level })))
      .toEqual(extractHeadingInfo(source).map(({ id, level }) => ({ id, level })));
  });
});
