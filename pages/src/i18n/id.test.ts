// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { readFileSync, readdirSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import { getDocContent, getDocTitle, hasTranslation, isPartialLocale, loadLanguageContent, searchDocs } from '../content/docs';
import type { DocSlug } from '../content/docs';
import { extractHeadingInfo } from '../utils/headingId';
import { en } from './en';
import { id } from './id';

const placeholders = (text: string) => text.match(/\{[^{}]+\}/g)?.sort() ?? [];
const docsRoot = join(dirname(fileURLToPath(import.meta.url)), '..', 'content', 'docs');
const docFiles = (locale: 'en' | 'id') =>
  readdirSync(join(docsRoot, locale), { recursive: true }).map(String).filter(path => path.endsWith('.md')).sort();
const frontmatter = /^---\r?\n[\s\S]*?\r?\n---\r?\n/;

describe('Indonesian localization', () => {
  it('covers the site catalog and preserves placeholders and line breaks', () => {
    expect(Object.keys(id).sort()).toEqual(Object.keys(en).sort());
    for (const key of Object.keys(en) as (keyof typeof en)[]) {
      expect(id[key].trim(), key).not.toBe('');
      expect(placeholders(id[key]), key).toEqual(placeholders(en[key]));
      expect(id[key].split('\n'), key).toHaveLength(en[key].split('\n').length);
    }
  });

  it('registers and loads every Indonesian document without English fallback', async () => {
    const [docs, english] = await Promise.all([loadLanguageContent('id'), loadLanguageContent('en')]);
    const localized = { language: 'id' as const, docs };
    const original = { language: 'en' as const, docs: english };

    expect(isPartialLocale('id')).toBe(false);
    expect(Object.keys(docs).sort()).toEqual(Object.keys(english).sort());
    for (const slug of Object.keys(english) as DocSlug[]) {
      expect(hasTranslation(slug, 'id'), slug).toBe(true);
      const content = getDocContent(slug, localized);
      expect(content, slug).not.toBe('');
      expect(content, slug).not.toBe(getDocContent(slug, original));
    }
    expect(getDocTitle('quickstart', localized)).toBe(id['docs.sidebar.quickstart']);
    expect(getDocTitle('coding-agents', localized)).toBe(id['docs.sidebar.codingAgents']);
  });

  it('searches Indonesian prose and retains English fallback for missing content', async () => {
    const [docs, english] = await Promise.all([loadLanguageContent('id'), loadLanguageContent('en')]);
    const localized = { language: 'id' as const, docs, english };
    const query = 'kriteria penerimaan';
    expect(searchDocs(query, localized)).toContainEqual({
      slug: 'reviewing-requirements',
      title: id['docs.sidebar.reviewingRequirements'],
      snippet: expect.stringContaining(query),
    });
    expect(searchDocs('agen pemrograman', localized)).toContainEqual(
      expect.objectContaining({ slug: 'coding-agents', title: id['docs.sidebar.codingAgents'] }),
    );
    expect(searchDocs('Coding Agent Integrations', localized).map(result => result.slug))
      .not.toContain('coding-agents');

    const partial = { ...localized, docs: { ...docs, quickstart: undefined } };
    expect(getDocTitle('quickstart', partial)).toBe(en['docs.sidebar.quickstart']);
    expect(searchDocs('Get your first code review running', partial)).toContainEqual(
      expect.objectContaining({ slug: 'quickstart', title: en['docs.sidebar.quickstart'] }),
    );
  });

  it('mirrors the English documentation directory', () => {
    expect(docFiles('id')).toEqual(docFiles('en'));
  });

  it.each(docFiles('en'))('preserves metadata, section levels, and anchors in %s', path => {
    const source = readFileSync(join(docsRoot, 'en', path), 'utf8');
    const translated = readFileSync(join(docsRoot, 'id', path), 'utf8');
    const metadata = (text: string) => text.match(frontmatter)?.[0].replace(/\r\n/g, '\n').replace(/^title: .+$/m, '');
    const sections = (text: string) =>
      extractHeadingInfo(text.replace(frontmatter, '')).map(({ id, level }) => ({ id, level }));

    expect(metadata(source)).toBeDefined();
    expect(metadata(translated)).toBe(metadata(source));
    expect(sections(translated)).toEqual(sections(source));
  });
});
