// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import DOMPurify from 'dompurify';
import { Marked } from 'marked';
import { describe, it, expect } from 'vitest';
import { extractHeadingInfo, parseExplicitHeadingId } from '../../utils/headingId';
import { resolveDocAnchor } from './anchors';
import legacyAnchors from '../../i18n/legacyDocAnchors.json';
import {
  getDocContent,
  getDocTitle,
  hasTranslation,
  isPartialLocale,
  loadLanguageContent,
  searchDocs,
} from './index';
import type { LoadedDocContent } from './index';
import type { DocSlug, LocalizedDocs } from './types';

const LANGUAGES = ['en', 'zh', 'ja', 'ko', 'ru', 'tr', 'pt', 'id'] as const;

/* Keep search result ordering stable as the directory grows. */
const EXPECTED_SLUG_ORDER: readonly DocSlug[] = [
  'quickstart',
  'installation',
  'configuration',
  'chatgpt-preview',
  'cli-reference',
  'review-rules',
  'reviewing-requirements',
  'architecture',
  'tools',
  'mcp',
  'viewer',
  'telemetry',
  'coding-agents',
  'agent-skill',
  'claude-code',
  'cicd',
  'delegate',
  'acp',
  'copilot-cli',
  'contributing',
  'faq',
];

describe('docs directory', () => {
  it.each([...LANGUAGES, 'vi'] as const)('serves quick start and agent setup for %s', async language => {
    const docs = await loadLanguageContent(language);
    const english = isPartialLocale(language) ? await loadLanguageContent('en') : undefined;
    for (const slug of ['quickstart', 'agent-skill'] as const) {
      expect(getDocContent(slug, { language, docs, english }).trim()).not.toBe('');
    }
  });

  it('availability matches the real language bundles', async () => {
    for (const lang of LANGUAGES) {
      const docs = await loadLanguageContent(lang);
      const bundledSlugs = Object.keys(docs) as DocSlug[];
      for (const slug of bundledSlugs) {
        expect(EXPECTED_SLUG_ORDER).toContain(slug);
      }
      for (const slug of EXPECTED_SLUG_ORDER) {
        expect(hasTranslation(slug, lang)).toBe(slug in docs);
      }
    }
  });

  it('reports the current locales as complete', () => {
    for (const lang of LANGUAGES) {
      expect(isPartialLocale(lang)).toBe(false);
    }
  });

  it('search results follow the canonical slug order', () => {
    const docs = Object.fromEntries(
      EXPECTED_SLUG_ORDER.map(slug => [slug, `body of ${slug} mentions shared-token`]),
    ) as LocalizedDocs;
    const results = searchDocs('shared-token', { language: 'en', docs });
    expect(results.map(r => r.slug)).toEqual([...EXPECTED_SLUG_ORDER]);
  });

  it.each(['en', 'vi'] as const)('loads and searches the English coding agent overview in %s', async language => {
    const docs = await loadLanguageContent(language);
    const english = language === 'en' ? undefined : await loadLanguageContent('en');
    const loaded = { language, docs, english };

    expect(hasTranslation('coding-agents', language)).toBe(language === 'en');
    expect(getDocContent('coding-agents', loaded)).toContain('QCA Forward');
    expect(searchDocs('Coding Agent Integrations', loaded)).toContainEqual({
      slug: 'coding-agents',
      title: 'Coding Agent Integrations',
      snippet: expect.stringContaining('coding agent integrations'),
    });
  });

  it('search skips empty entries and matches English fallbacks for partial locales', () => {
    const docs: LocalizedDocs = { quickstart: 'alpha-token only in the locale' };
    const english: LocalizedDocs = { faq: 'beta-token only in english' };
    const loaded: LoadedDocContent = { language: 'ru', docs, english };

    expect(searchDocs('alpha-token', loaded).map(r => r.slug)).toEqual(['quickstart']);
    expect(searchDocs('beta-token', loaded).map(r => r.slug)).toEqual(['faq']);
    expect(searchDocs('not-in-any-bundle', loaded)).toEqual([]);
    expect(searchDocs('   ', loaded)).toEqual([]);
  });

  it('content and title come from the loaded language with frontmatter stripped', async () => {
    const docs = await loadLanguageContent('en');
    const loaded: LoadedDocContent = { language: 'en', docs };

    const content = getDocContent('quickstart', loaded);
    expect(content.startsWith('---')).toBe(false);
    expect(content).toContain('code review');
    expect(getDocTitle('quickstart', loaded)).toBe('QuickStart');
  });

  it('title falls back to the slug when the body has no frontmatter', () => {
    const loaded: LoadedDocContent = { language: 'en', docs: { faq: 'plain body without frontmatter' } };
    expect(getDocTitle('faq', loaded)).toBe('faq');
    expect(getDocContent('faq', loaded)).toBe('plain body without frontmatter');
  });

  it('search over real English content returns contextual snippets', async () => {
    const docs = await loadLanguageContent('en');
    const results = searchDocs('Prerequisites', { language: 'en', docs });

    expect(results.length).toBeGreaterThan(0);
    for (const result of results) {
      expect(result.snippet.length).toBeGreaterThan(0);
      expect(EXPECTED_SLUG_ORDER).toContain(result.slug);
    }
    expect(results.map(r => r.slug)).toEqual(
      [...EXPECTED_SLUG_ORDER].filter(slug => results.some(r => r.slug === slug)),
    );
  });

  it('keeps heading markers out of search matches and snippets', () => {
    const docs = { faq: '## New title {#original-section}\n\nVisible text' };
    const loaded = { language: 'en' as const, docs };
    expect(searchDocs('original-section', loaded)).toEqual([]);
    const { snippet } = searchDocs('New title', loaded)[0];
    expect(snippet).toContain('New title');
    expect(snippet).not.toContain('original-section');
  });
});

describe('document anchors', () => {
  it.each([...LANGUAGES, 'vi'] as const)('checks explicit sections and fragment links in %s', async language => {
    const english = await loadLanguageContent('en');
    const docs = await loadLanguageContent(language);
    const loaded = { language, docs, english: isPartialLocale(language) ? english : undefined };
    const parser = new Marked();
    const sections = new Map<string, Map<string, number>>();
    const links: { slug: DocSlug; href: string }[] = [];

    for (const slug of EXPECTED_SLUG_ORDER) {
      const body = getDocContent(slug, loaded);
      const ids = new Map<string, number>();
      parser.walkTokens(parser.lexer(body), token => {
        if (token.type === 'heading') {
          // Check the authored ID before the renderer can generate or suffix it.
          const { id } = parseExplicitHeadingId(token.text);
          const label = `${language}/${slug}: ${token.text}`;
          if (!id || !/^(?=.*[a-z])[a-z0-9]+(?:-[a-z0-9]+)*$/.test(id)) {
            throw new Error(`Missing or invalid explicit anchor in ${label}`);
          }
          expect(DOMPurify.isValidAttribute(`h${token.depth}`, 'id', id), `Sanitizer drops ${label}`).toBe(true);
          expect(ids.has(id), `Duplicate anchor in ${label}`).toBe(false);
          ids.set(id, token.depth);
        } else if (token.type === 'link' && token.href.includes('#')) {
          links.push({ slug, href: token.href });
        }
      });
      const source = getDocContent(slug, { language: 'en', docs: english });
      const expected = extractHeadingInfo(source).map(({ id, level }) => [id, level] as const);
      expect(ids, `${language}/${slug}`).toEqual(new Map(expected));
      sections.set(`/docs/${slug}`, ids);
    }

    for (const { slug, href } of links) {
      const base = new URL(`https://example.org/docs/${slug}`);
      const url = new URL(href, base);
      if (url.origin !== base.origin) continue;
      const target = sections.get(url.pathname);
      expect(target?.has(url.hash.slice(1)), `${language}/${slug} -> ${href}`).toBe(true);
    }
  });

  it('keeps old bookmarks distinct from headings and points them directly to existing sections', async () => {
    const docs = await loadLanguageContent('en');
    for (const [slug, aliases] of Object.entries(legacyAnchors)) {
      const body = getDocContent(slug as DocSlug, { language: 'en', docs });
      const ids = new Set(extractHeadingInfo(body).map(h => h.id));
      for (const [alias, target] of Object.entries(aliases)) {
        const label = `${slug}#${alias}`;
        expect(ids.has(alias), label).toBe(false);
        for (const id of typeof target === 'string' ? [target] : Object.values(target)) {
          expect(ids.has(id), `${label} -> ${id}`).toBe(true);
        }
      }
    }
  });

  it('distinguishes ambiguous bookmarks by locale and preserves unambiguous ones across locales', () => {
    expect(resolveDocAnchor('faq', 'ja', '-2')).toBe('my-file-isn-t-being-reviewed');
    expect(resolveDocAnchor('faq', 'ru', '-2')).toBe('filtering-rules');
    expect(resolveDocAnchor('faq', 'en', '-2')).toBe('-2');
    expect(resolveDocAnchor('faq', 'pt', 'filtering--rules')).toBe('filtering-rules');
    expect(resolveDocAnchor('tools', 'ja', 'schema-2')).toBe('file-read-schema');
    expect(resolveDocAnchor('faq', 'ja', 'schema-2')).toBe('schema-2');
  });
});
