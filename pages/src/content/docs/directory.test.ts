// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { describe, it, expect } from 'vitest';
import { marked } from 'marked';
import { providerLabels } from '../../i18n/providerLabels';
import providers from './generated/providers.json';
import {
  getDocContent,
  getDocTitle,
  hasTranslation,
  isPartialLocale,
  loadLanguageContent,
  searchDocs,
} from './index';
import { splitQuickStart } from './quickstart';
import { adjacentDocs, docOrder } from './navigation';
import type { LoadedDocContent } from './index';
import type { DocSlug, LocalizedDocs } from './types';

const LANGUAGES = ['en', 'zh', 'ja', 'ko', 'ru', 'tr', 'pt', 'id'] as const;

/* Keep search result ordering stable as the directory grows. */
const EXPECTED_SLUG_ORDER: readonly DocSlug[] = [
  'quickstart',
  'installation',
  'configuration',
  'chatgpt-preview',
  'review',
  'scan',
  'review-rules',
  'reviewing-requirements',
  'viewer',
  'coding-agents',
  'agent-skill',
  'claude-code',
  'copilot-cli',
  'delegate',
  'cicd',
  'mcp',
  'acp',
  'cli-reference',
  'advanced-configuration',
  'telemetry',
  'faq',
  'contributing',
  'architecture',
  'tools',
];

describe('docs directory', () => {
  it.each([...LANGUAGES, 'vi'] as const)('renders and searches the shared provider table in %s', async language => {
    const docs = await loadLanguageContent(language);
    const english = isPartialLocale(language) ? await loadLanguageContent('en') : undefined;
    const loaded = { language, docs, english };
    const content = getDocContent('configuration', loaded);
    expect(content).not.toContain('<!-- docs:provider-rows -->');
    if (language === 'vi') expect(docs.configuration).toBeUndefined();

    const page = document.createElement('div');
    page.innerHTML = marked.parse(content, { async: false });
    const rows = [...page.querySelectorAll<HTMLTableRowElement>('details table tbody tr')];
    expect(rows.map(row => row.cells[0].textContent)).toEqual(providers.map(p => p.name));
    const labels = providerLabels[language === 'vi' ? 'en' : language];
    const cells = (name: string) => rows.find(row => row.cells[0].textContent === name)!.cells;
    expect(cells('bedrock')[2].textContent).toBe(labels.region.replace(/`/g, ''));
    expect(cells('bedrock')[3].textContent).toBe(labels.credentials);
    expect(cells('chatgpt')[3].textContent).toBe(labels.signIn);
    expect(cells('mistral')[3].textContent).toBe('MISTRAL_API_KEY');

    for (const query of ['mistral', 'Z_AI_CODING_API_KEY', 'z_ai_coding_api_key']) {
      expect(searchDocs(query, loaded).some(hit => hit.slug === 'configuration')).toBe(true);
    }
    expect(searchDocs('docs:provider-rows', loaded)).toEqual([]);
  });

  it.each([...LANGUAGES, 'vi'] as const)('serves quick start and agent setup for %s', async language => {
    const docs = await loadLanguageContent(language);
    const english = isPartialLocale(language) ? await loadLanguageContent('en') : undefined;
    for (const slug of ['quickstart', 'agent-skill'] as const) {
      expect(getDocContent(slug, { language, docs, english }).trim()).not.toBe('');
    }
  });

  it.each([...LANGUAGES, 'vi'] as const)('searches both quick start panels in %s', async language => {
    const docs = await loadLanguageContent(language);
    const english = isPartialLocale(language) ? await loadLanguageContent('en') : undefined;
    const loaded = { language, docs, english };
    const panels = splitQuickStart(getDocContent('quickstart', loaded));
    expect(panels?.agent).toContain('open-code-review-delegate');
    expect(panels?.cli).toContain('ocr review --preview');
    expect(searchDocs('npx skills add', loaded)[0]).toMatchObject({ slug: 'quickstart' });
    expect(searchDocs('ocr review --preview', loaded)[0]).toMatchObject({ slug: 'quickstart', mode: 'cli' });
  });

  it('gives each page a unique navigation entry', () => {
    expect(new Set(docOrder).size).toBe(docOrder.length);
  });

  it.each(LANGUAGES)('defines each quick start panel exactly once and in order in %s', async language => {
    const docs = await loadLanguageContent(language);
    const body = getDocContent('quickstart', { language, docs });
    expect(body.match(/<!-- (?:agent|cli) -->/g)).toEqual(['<!-- agent -->', '<!-- cli -->']);
  });

  it('follows the guide without paging into setup, integrations or contributor material', () => {
    expect(adjacentDocs('quickstart').nextDoc.slug).toBe('review');
    expect(adjacentDocs('review').prevDoc.slug).toBe('quickstart');
    expect(adjacentDocs('review').nextDoc.slug).toBe('scan');
    expect(adjacentDocs('viewer').nextDoc).toBeUndefined();
    expect(adjacentDocs('faq').nextDoc).toBeUndefined();
    expect(adjacentDocs('contributing').prevDoc).toBeUndefined();
    expect(adjacentDocs('contributing').nextDoc.slug).toBe('architecture');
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
      title: 'Coding Agents',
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
    expect(getDocTitle('quickstart', loaded)).toBe('Quick Start');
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
});
