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
const localizedSlugs: readonly DocSlug[] = [
  'quickstart', 'installation', 'configuration', 'chatgpt-preview', 'cli-reference',
  'review-rules', 'reviewing-requirements', 'architecture', 'tools', 'viewer', 'telemetry', 'contributing',
];
const localizedFiles = localizedSlugs.map(slug => slug + '.md').sort();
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

  it('registers the translated articles and serves English for the rest', async () => {
    const [docs, english] = await Promise.all([loadLanguageContent('id'), loadLanguageContent('en')]);
    const localized = { language: 'id' as const, docs, english };
    const original = { language: 'en' as const, docs: english };

    expect(isPartialLocale('id')).toBe(true);
    expect(Object.keys(docs).sort()).toEqual([...localizedSlugs].sort());
    for (const slug of Object.keys(english) as DocSlug[]) {
      const isLocalized = localizedSlugs.includes(slug);
      expect(hasTranslation(slug, 'id'), slug).toBe(isLocalized);
      const content = getDocContent(slug, localized);
      const englishContent = getDocContent(slug, original);
      if (isLocalized) {
        expect(content).not.toBe('');
        expect(content).not.toBe(englishContent);
      } else {
        expect(content).toBe(englishContent);
        expect(getDocTitle(slug, localized), slug).toBe(getDocTitle(slug, original));
      }
    }
    expect(getDocTitle('quickstart', localized)).toBe(id['docs.sidebar.quickstart']);
  });

  it('searches Indonesian prose and retains English fallback for missing content', async () => {
    const [docs, english] = await Promise.all([loadLanguageContent('id'), loadLanguageContent('en')]);
    const localized = { language: 'id' as const, docs, english };
    const query = 'peninjauan kode pertama';
    expect(searchDocs(query, localized)).toContainEqual({
      slug: 'quickstart',
      title: id['docs.sidebar.quickstart'],
      snippet: expect.stringContaining(query),
    });
    expect(searchDocs('kriteria penerimaan', localized)).toContainEqual(
      expect.objectContaining({
        slug: 'reviewing-requirements',
        title: id['docs.sidebar.reviewingRequirements'],
      }),
    );

    expect(searchDocs('Coding Agent Integrations', localized)).toContainEqual(
      expect.objectContaining({ slug: 'coding-agents', title: 'Coding Agent Integrations' }),
    );
    expect(searchDocs('Get your first code review running', localized).map(result => result.slug))
      .not.toContain('quickstart');
  });

  it('contains only the registered Indonesian Markdown files', () => {
    const files = readdirSync(join(docsRoot, 'id'), { recursive: true }).map(String)
      .filter(path => path.endsWith('.md')).sort();
    expect(files).toEqual(localizedFiles);
  });

  it.each(localizedFiles)('preserves metadata, section levels, and anchors in %s', path => {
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
