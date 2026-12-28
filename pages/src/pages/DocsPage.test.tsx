// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import React from 'react';
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, screen, fireEvent, act, waitFor, cleanup } from '@testing-library/react';
import { MemoryRouter, Routes, Route, useNavigate, useLocation } from 'react-router-dom';
import { useTransitionedLocation } from '../hooks/useTransitionedLocation';
import { LanguageProvider, useTranslation } from '../i18n';
import { en } from '../i18n/en';
import { vi as vietnamese } from '../i18n/vi';
import { zh } from '../i18n/zh';
import type { Language } from '../i18n/types';
import DocsPage from './DocsPage';

/* Deferred loads let each test resolve or reject a language bundle at a
 * chosen moment. The mock mirrors the real loader's contract: successful
 * loads stay cached for the session, failures do not. Translation
 * availability is controllable per language so partial-locale fallback can
 * be exercised with fixtures. */
const h = vi.hoisted(() => ({
  pending: {} as Record<string, { resolve: (docs: Record<string, string>) => void; reject: (err: unknown) => void }[]>,
  loadCalls: [] as string[],
  cache: {} as Record<string, Record<string, string>>,
  inFlight: {} as Record<string, Promise<Record<string, string>> | undefined>,
  available: {} as Record<string, string[]>,
}));

vi.mock('../content/docs', () => ({
  loadLanguageContent: (lang: string) => {
    if (h.cache[lang]) return Promise.resolve(h.cache[lang]);
    if (h.inFlight[lang]) return h.inFlight[lang];
    h.loadCalls.push(lang);
    const promise = new Promise<Record<string, string>>((resolve, reject) => {
      (h.pending[lang] ??= []).push({
        resolve: (docs: Record<string, string>) => {
          h.cache[lang] = docs;
          h.inFlight[lang] = undefined;
          resolve(docs);
        },
        reject: (error: unknown) => {
          h.inFlight[lang] = undefined;
          reject(error);
        },
      });
    });
    h.inFlight[lang] = promise;
    return promise;
  },
  hasTranslation: (slug: string, lang: string) => (h.available[lang] ?? []).includes(slug),
  isPartialLocale: (lang: string) => (h.available[lang] ?? []).length < (h.available.en ?? []).length,
  getDocContent: (slug: string, loaded: { docs: Record<string, string>; english?: Record<string, string> }) =>
    loaded.docs[slug] ?? loaded.english?.[slug] ?? '',
  getDocTitle: (slug: string, loaded: { docs: Record<string, string>; english?: Record<string, string> }) => {
    const body = loaded.docs[slug] ?? loaded.english?.[slug] ?? '';
    return body ? `Title: ${body}` : slug;
  },
  searchDocs: (query: string, loaded: { docs: Record<string, string>; english?: Record<string, string> }) => {
    const q = query.trim().toLowerCase();
    if (!q) return [];
    const out: { slug: string; title: string; snippet: string }[] = [];
    const seen = new Set<string>();
    for (const source of [loaded.docs, loaded.english]) {
      if (!source) continue;
      for (const slug of Object.keys(source)) {
        if (seen.has(slug)) continue;
        seen.add(slug);
        if ((source[slug] ?? '').toLowerCase().includes(q)) {
          out.push({ slug, title: slug, snippet: '...' });
        }
      }
    }
    return out;
  },
}));

vi.mock('../components/Navbar', () => ({ default: () => <nav data-testid="navbar" /> }));
vi.mock('../components/Footer', () => ({ default: () => <footer data-testid="footer" /> }));
const renderDiagram = vi.hoisted(() => vi.fn());
vi.mock('mermaid', () => ({ default: { initialize: vi.fn(), render: renderDiagram } }));
vi.mock('../components/MarkdownRenderer', async importOriginal => {
  const { default: MarkdownRenderer } = await importOriginal<typeof import('../components/MarkdownRenderer')>();
  return {
    default: (props: React.ComponentProps<typeof MarkdownRenderer>) => (
      <div data-testid="markdown" data-content={props.content}>
        <MarkdownRenderer {...props} />
      </div>
    ),
  };
});
vi.mock('../hooks/useResponsive', () => ({ useResponsive: () => ({ isMobile: false }) }));

function SwitchLangButton({ to }: { to: Language }) {
  const { setLanguage } = useTranslation();
  return <button data-testid={`switch-${to}`} onClick={() => setLanguage(to)} />;
}

const ALL_TEST_SLUGS = ['quickstart', 'installation'];

function resetFixtures() {
  h.loadCalls.length = 0;
  h.cache = {};
  h.inFlight = {};
  h.available = { en: [...ALL_TEST_SLUGS], zh: [...ALL_TEST_SLUGS], ja: [...ALL_TEST_SLUGS] };
  for (const key of Object.keys(h.pending)) delete h.pending[key];
}

/* Back/forward buttons driven through the router's history stack, standing
 * in for browser navigation. */
function NavHistoryButtons() {
  const navigate = useNavigate();
  return (
    <>
      <button data-testid="go-back" onClick={() => navigate(-1)} />
      <button data-testid="go-forward" onClick={() => navigate(1)} />
    </>
  );
}

function CurrentLocation() {
  const { pathname, search, hash } = useLocation();
  return <div data-testid="location">{pathname}{search}{hash}</div>;
}

function DocRoutes() {
  const location = useTransitionedLocation();
  return (
    <Routes location={location}>
      <Route path="/docs/:slug" element={<DocsPage />} />
    </Routes>
  );
}

function renderDocsPage(initialLang: Language = 'en', initialEntry: string | string[] = '/docs/quickstart') {
  window.localStorage.setItem('ocr-lang', initialLang);
  return render(
    <MemoryRouter initialEntries={typeof initialEntry === 'string' ? [initialEntry] : initialEntry}>
      <LanguageProvider>
        <SwitchLangButton to="en" />
        <SwitchLangButton to="zh" />
        <SwitchLangButton to="ja" />
        <NavHistoryButtons />
        <CurrentLocation />
        <DocRoutes />
      </LanguageProvider>
    </MemoryRouter>,
  );
}

function openSearch() {
  fireEvent.keyDown(window, { key: 'k', ctrlKey: true });
}

function typeQuery(value: string) {
  fireEvent.change(screen.getByRole('textbox'), { target: { value } });
}

function mockReload(): ReturnType<typeof vi.fn> {
  const reloadSpy = vi.fn();
  vi.spyOn(window, 'location', 'get').mockReturnValue({
    reload: reloadSpy,
    href: 'http://localhost/',
  } as unknown as Location);
  return reloadSpy;
}

const scrollIntoView = vi.fn();
let updateIntersections: (entries: Pick<IntersectionObserverEntry, 'target' | 'isIntersecting'>[]) => void;

beforeEach(() => {
  window.localStorage.clear();
  window.scrollTo = () => {};
  resetFixtures();
  Element.prototype.scrollIntoView = scrollIntoView;
  class IntersectionObserverStub {
    constructor(callback: typeof updateIntersections) {
      updateIntersections = callback;
    }
    observe() {}
    unobserve() {}
    disconnect() {}
    takeRecords() { return []; }
  }
  (window as unknown as { IntersectionObserver: unknown }).IntersectionObserver = IntersectionObserverStub;
  scrollIntoView.mockClear();
});

afterEach(() => {
  cleanup();
});

describe('DocsPage', () => {
  it('redirects an unknown doc slug to the canonical quickstart URL', async () => {
    renderDocsPage('en', '/docs/troubleshooting/?source=missing#timeout-errorsuttggggg');

    await waitFor(() => {
      expect(screen.getByTestId('location').textContent).toBe('/docs/quickstart');
    });

    await act(async () => {
      h.pending.en[0].resolve({ quickstart: 'quickstart body' });
    });
    expect(screen.getByTestId('markdown').getAttribute('data-content')).toBe('quickstart body');
  });

  it('keeps a known doc slug and its fragment on their own URL', async () => {
    renderDocsPage('en', '/docs/installation#intro');

    await act(async () => {
      h.pending.en[0].resolve({ installation: '## Intro\n\ninstallation body' });
    });

    expect(screen.getByTestId('location').textContent).toBe('/docs/installation#intro');
    expect(screen.getByTestId('markdown').getAttribute('data-content')).toContain('installation body');
  });

  it('opens the coding agent overview directly and places it first in Integrations', async () => {
    renderDocsPage('en', '/docs/coding-agents');

    await act(async () => {
      h.pending.en[0].resolve({
        'coding-agents': 'coding agent overview',
        telemetry: 'telemetry body',
        'agent-skill': 'agent skill body',
      });
    });

    expect(screen.getByTestId('location').textContent).toBe('/docs/coding-agents');
    expect(screen.getByTestId('markdown')).toHaveAttribute('data-content', 'coding agent overview');
    const firstIntegration = screen.getByText(en['docs.sidebar.integrations'])
      .parentElement?.parentElement?.nextElementSibling;
    expect(firstIntegration?.textContent).toBe('Coding Agent Integrations');

    fireEvent.click(screen.getByRole('button', { name: /^‹\s*Telemetry$/ }));
    expect(screen.getByTestId('location').textContent).toBe('/docs/telemetry');
    fireEvent.click(screen.getAllByText('Coding Agent Integrations')[0]);
    expect(screen.getByTestId('location').textContent).toBe('/docs/coding-agents');
    fireEvent.click(screen.getByRole('button', { name: /^Agent Skill\s*›$/ }));
    expect(screen.getByTestId('location').textContent).toBe('/docs/agent-skill');
  });

  it('replaces the unknown URL so Back returns to the previous document', async () => {
    renderDocsPage('en', ['/docs/installation', '/docs/unknown#missing']);

    await waitFor(() => {
      expect(screen.getByTestId('location').textContent).toBe('/docs/quickstart');
    });

    fireEvent.click(screen.getByTestId('go-back'));
    await waitFor(() => {
      expect(screen.getByTestId('location').textContent).toBe('/docs/installation');
    });
  });

  it('shows a loading state, then renders the loaded content', async () => {
    renderDocsPage('en');

    expect(screen.getByRole('status').textContent).toBe('Loading documentation...');
    expect(screen.queryByTestId('markdown')).toBeNull();

    await act(async () => {
      h.pending.en[0].resolve({ quickstart: 'quickstart body' });
    });

    expect(screen.getByTestId('markdown').getAttribute('data-content')).toBe('quickstart body');
    expect(screen.getByText('Title: quickstart body')).toBeTruthy();
  });

  it('ignores a stale response after a language switch', async () => {
    renderDocsPage('en');
    expect(h.loadCalls).toEqual(['en']);

    fireEvent.click(screen.getByTestId('switch-zh'));
    await act(async () => {
      h.pending.en[0].resolve({ quickstart: 'stale en body' });
    });

    // The stale English response must not render.
    expect(screen.queryByTestId('markdown')).toBeNull();
    expect(screen.getByRole('status')).toBeTruthy();

    await act(async () => {
      h.pending.zh[0].resolve({ quickstart: 'zh quickstart body' });
    });

    expect(screen.getByTestId('markdown').getAttribute('data-content')).toBe('zh quickstart body');
  });

  it('ignores intermediate responses after rapid language switches', async () => {
    renderDocsPage('en');
    expect(h.loadCalls).toEqual(['en']);

    fireEvent.click(screen.getByTestId('switch-zh'));
    fireEvent.click(screen.getByTestId('switch-ja'));

    await act(async () => {
      h.pending.en[0].resolve({ quickstart: 'stale en body' });
      h.pending.zh[0].resolve({ quickstart: 'stale zh body' });
    });

    // Neither stale response may render; the page is still loading Japanese.
    expect(screen.queryByTestId('markdown')).toBeNull();
    expect(screen.getByRole('status')).toBeTruthy();

    await act(async () => {
      h.pending.ja[0].resolve({ quickstart: 'ja quickstart body' });
    });

    expect(screen.getByTestId('markdown').getAttribute('data-content')).toBe('ja quickstart body');
  });

  it('shows an error with a retry action and recovers without a reload', async () => {
    renderDocsPage('en');

    await act(async () => {
      h.pending.en[0].reject(new Error('chunk load failed'));
    });

    expect(screen.getByRole('alert').textContent).toContain('Failed to load documentation content.');

    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    expect(h.loadCalls.filter(c => c === 'en').length).toBe(2);

    await act(async () => {
      h.pending.en[1].resolve({ quickstart: 'recovered body' });
    });

    expect(screen.getByTestId('markdown').getAttribute('data-content')).toBe('recovered body');
  });

  it('keeps transient main-language failures retryable in place', async () => {
    renderDocsPage('en');

    await act(async () => {
      h.pending.en[0].reject(new Error('temporary network failure'));
    });

    expect(screen.getByRole('button', { name: en['docs.content.retry'] })).toBeTruthy();
    expect(screen.queryByRole('button', { name: en['error.reload'] })).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: en['docs.content.retry'] }));
    await act(async () => {
      h.pending.en[1].resolve({ quickstart: 'recovered body' });
    });

    expect(screen.getByTestId('markdown').getAttribute('data-content')).toBe('recovered body');
  });

  it('offers guarded page reload after repeated stale main-language chunk failures', async () => {
    const reloadSpy = mockReload();
    renderDocsPage('en');

    await act(async () => {
      h.pending.en[0].reject(new Error('Loading chunk 7 failed.'));
    });
    expect(screen.queryByRole('button', { name: en['error.reload'] })).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: en['docs.content.retry'] }));
    await act(async () => {
      h.pending.en[1].reject(new Error('Loading chunk 7 failed.'));
    });

    expect(screen.getByRole('button', { name: en['error.reload'] })).toBeTruthy();
    sessionStorage.setItem('ocr-chunk-reload-attempted', 'true');
    fireEvent.click(screen.getByRole('button', { name: en['error.reload'] }));
    expect(sessionStorage.getItem('ocr-chunk-reload-attempted')).toBeNull();
    expect(reloadSpy).toHaveBeenCalledTimes(1);
  });
  it('navigating to another article in the same language reuses the loaded content', async () => {
    renderDocsPage('en');

    await act(async () => {
      h.pending.en[0].resolve({ quickstart: 'quickstart body', installation: 'installation body' });
    });

    // The sidebar entry is the first 'Installation' text in the DOM (the
    // prev/next pagination uses the same label).
    fireEvent.click(screen.getAllByText('Installation')[0]);

    await waitFor(() => {
      expect(screen.getByTestId('markdown').getAttribute('data-content')).toBe('installation body');
    });
    expect(h.loadCalls.filter(c => c === 'en').length).toBe(1);
  });

  it('reuses the cached language content after switching away and back', async () => {
    renderDocsPage('en');

    await act(async () => {
      h.pending.en[0].resolve({ quickstart: 'en body' });
    });

    fireEvent.click(screen.getByTestId('switch-zh'));
    await act(async () => {
      h.pending.zh[0].resolve({ quickstart: 'zh body' });
    });

    fireEvent.click(screen.getByTestId('switch-en'));

    // English resolves from the session cache without a fresh load.
    expect(h.loadCalls.filter(c => c === 'en').length).toBe(1);
    await waitFor(() => {
      expect(screen.getByTestId('markdown').getAttribute('data-content')).toBe('en body');
    });
  });

  /* ─── Search content states ─── */

  it('opens the English overview from Vietnamese search and preserves its URL on language change', async () => {
    h.available.en = [...ALL_TEST_SLUGS, 'coding-agents'];
    h.available.zh = [...ALL_TEST_SLUGS, 'coding-agents'];
    renderDocsPage('vi');

    await act(async () => {
      h.pending.vi[0].resolve({});
    });
    openSearch();
    typeQuery('QCA Forward');
    await act(async () => {
      h.pending.en[0].resolve({ quickstart: 'quickstart body', 'coding-agents': 'QCA Forward overview' });
    });
    fireEvent.click(screen.getByRole('button', { name: /coding-agents/ }));

    expect(screen.getByTestId('location').textContent).toBe('/docs/coding-agents');
    expect(screen.getByTestId('markdown')).toHaveAttribute('data-content', 'QCA Forward overview');
    expect(screen.getByText(vietnamese['docs.sidebar.codingAgents'])).toBeVisible();

    fireEvent.click(screen.getByTestId('switch-zh'));
    await act(async () => {
      h.pending.zh[0].resolve({ 'coding-agents': 'localized coding agent overview' });
    });

    expect(screen.getByTestId('location').textContent).toBe('/docs/coding-agents');
    expect(screen.getByTestId('markdown')).toHaveAttribute('data-content', 'localized coding agent overview');
    expect(screen.getByText(zh['docs.sidebar.codingAgents'])).toBeVisible();
  });

  it('search shows loading while content is pending, then results after arrival', async () => {
    renderDocsPage('en');
    openSearch();
    typeQuery('body');

    // The search must not claim "no results" before its content arrives.
    expect(screen.getByText('Searching...')).toBeTruthy();
    expect(screen.queryByText('No results found')).toBeNull();

    await act(async () => {
      h.pending.en[0].resolve({ quickstart: 'quickstart body' });
    });

    // The query is re-evaluated against the arrived content.
    expect(screen.getByRole('button', { name: /quickstart/ })).toBeTruthy();
    expect(screen.queryByText('Searching...')).toBeNull();
    expect(screen.queryByText('No results found')).toBeNull();
  });

  it('search shows an error with retry when the language content fails, then recovers', async () => {
    renderDocsPage('en');

    await act(async () => {
      h.pending.en[0].reject(new Error('chunk load failed'));
    });

    openSearch();
    typeQuery('body');

    expect(screen.getByText('Search content failed to load.')).toBeTruthy();
    expect(screen.queryByText('No results found')).toBeNull();

    // Both the page and the modal expose a retry; either recovers the search.
    fireEvent.click(screen.getAllByRole('button', { name: 'Retry' })[0]);
    expect(h.loadCalls.filter(c => c === 'en').length).toBe(2);

    await act(async () => {
      h.pending.en[1].resolve({ quickstart: 'quickstart body' });
    });

    expect(screen.getByRole('button', { name: /quickstart/ })).toBeTruthy();
  });

  it('search follows language switches with an open query', async () => {
    renderDocsPage('en');

    await act(async () => {
      h.pending.en[0].resolve({ quickstart: 'en match' });
    });

    openSearch();
    typeQuery('match');
    expect(screen.getByRole('button', { name: /quickstart/ })).toBeTruthy();

    fireEvent.click(screen.getByTestId('switch-zh'));
    // The pending language shows a loading state (in the new locale), not
    // stale results or a misleading "no results".
    expect(screen.getByText(zh['docs.search.loading'])).toBeTruthy();
    expect(screen.queryByRole('button', { name: /quickstart/ })).toBeNull();

    await act(async () => {
      h.pending.zh[0].resolve({ quickstart: 'zh match' });
    });

    expect(screen.getByRole('button', { name: /quickstart/ })).toBeTruthy();
    expect(screen.queryByText(zh['docs.search.loading'])).toBeNull();
  });

  /* ─── English fallback for partial locales ─── */

  it('renders a missing article through the English fallback for a partial locale', async () => {
    h.available.zh = ['quickstart'];
    renderDocsPage('zh', '/docs/installation');

    await act(async () => {
      h.pending.zh[0].resolve({ quickstart: 'zh quickstart' });
    });

    // The article is missing in the partial locale, so the page waits on the
    // English fallback rather than rendering an empty body.
    expect(screen.getByRole('status').textContent).toBe(zh['docs.content.loading']);
    expect(h.loadCalls).toEqual(['zh', 'en']);

    await act(async () => {
      h.pending.en[0].resolve({ installation: 'en installation body' });
    });

    expect(screen.getByTestId('markdown').getAttribute('data-content')).toBe('en installation body');
  });

  it('exposes retry when the English fallback fails for a missing article', async () => {
    h.available.zh = ['quickstart'];
    renderDocsPage('zh', '/docs/installation');

    await act(async () => {
      h.pending.zh[0].resolve({ quickstart: 'zh quickstart' });
    });
    await act(async () => {
      h.pending.en[0].reject(new Error('en chunk load failed'));
    });

    expect(screen.getByRole('alert').textContent).toContain(zh['docs.content.loadError']);
    expect(screen.queryByTestId('markdown')).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: zh['docs.content.retry'] }));
    expect(h.loadCalls.filter(c => c === 'en').length).toBe(2);

    await act(async () => {
      h.pending.en[1].resolve({ installation: 'en installation body' });
    });

    expect(screen.getByTestId('markdown').getAttribute('data-content')).toBe('en installation body');
  });

  it('offers guarded page reload after repeated stale English fallback failures', async () => {
    const reloadSpy = mockReload();
    h.available.zh = ['quickstart'];
    renderDocsPage('zh', '/docs/installation');

    await act(async () => {
      h.pending.zh[0].resolve({ quickstart: 'zh quickstart' });
    });
    await act(async () => {
      h.pending.en[0].reject(new Error('Failed to fetch dynamically imported module: /en.js'));
    });

    expect(screen.queryByRole('button', { name: zh['error.reload'] })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: zh['docs.content.retry'] }));

    await act(async () => {
      h.pending.en[1].reject(new Error('Failed to fetch dynamically imported module: /en.js'));
    });

    expect(screen.getByRole('button', { name: zh['error.reload'] })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: zh['error.reload'] }));
    expect(reloadSpy).toHaveBeenCalledTimes(1);
  });
  it('uses cached English content after a failed fallback and language round trip', async () => {
    h.available.zh = ['quickstart'];
    renderDocsPage('zh', '/docs/installation');

    await act(async () => {
      h.pending.zh[0].resolve({ quickstart: 'zh quickstart' });
    });
    expect(h.loadCalls).toEqual(['zh', 'en']);

    await act(async () => {
      h.pending.en[0].reject(new Error('en fallback failed'));
    });
    expect(screen.getByRole('alert').textContent).toContain(zh['docs.content.loadError']);
    expect(screen.getByRole('button', { name: zh['docs.content.retry'] })).toBeTruthy();
    expect(screen.queryByTestId('markdown')).toBeNull();

    fireEvent.click(screen.getByTestId('switch-en'));
    expect(h.loadCalls).toEqual(['zh', 'en', 'en']);
    await act(async () => {
      h.pending.en[1].resolve({ installation: 'en installation body' });
    });
    expect(screen.getByTestId('markdown').getAttribute('data-content')).toBe('en installation body');
    expect(screen.queryByRole('alert')).toBeNull();

    fireEvent.click(screen.getByTestId('switch-zh'));
    await waitFor(() => {
      expect(screen.getByTestId('markdown').getAttribute('data-content')).toBe('en installation body');
    });

    expect(screen.getByTestId('location').textContent).toBe('/docs/installation');
    expect(screen.queryByRole('alert')).toBeNull();
    expect(screen.queryByText(zh['docs.content.loading'])).toBeNull();
    expect(screen.queryByRole('button', { name: zh['docs.content.retry'] })).toBeNull();
    expect(h.loadCalls).toEqual(['zh', 'en', 'en']);
  });

  it('reattaches the shared fallback response after navigating to another missing article', async () => {
    h.available.zh = [];
    renderDocsPage('zh', '/docs/installation');

    await act(async () => {
      h.pending.zh[0].resolve({});
    });
    expect(h.loadCalls).toEqual(['zh', 'en']);

    fireEvent.click(screen.getAllByText(zh['docs.sidebar.configuration'])[0]);
    expect(h.loadCalls.filter(c => c === 'en').length).toBe(1);

    await act(async () => {
      h.pending.en[0].resolve({ configuration: 'current configuration body' });
    });
    await waitFor(() => {
      expect(screen.getByTestId('markdown').getAttribute('data-content')).toBe('current configuration body');
    });
  });
  it('reattaches one delayed English bundle after rapid search changes', async () => {
    h.available.zh = ['quickstart'];
    renderDocsPage('zh', '/docs/quickstart');

    await act(async () => {
      h.pending.zh[0].resolve({ quickstart: 'zh quickstart' });
    });

    openSearch();
    typeQuery('installation');
    typeQuery('configuration');
    expect(h.loadCalls).toEqual(['zh', 'en']);

    await act(async () => {
      h.pending.en[0].resolve({
        installation: 'installation result',
        configuration: 'configuration result',
      });
    });

    expect(screen.getByRole('button', { name: /configuration/ })).toBeTruthy();
    expect(screen.queryByText(zh['docs.search.loading'])).toBeNull();
  });

  it('completes the search after a trailing-space edit while the fallback is in flight', async () => {
    h.available.zh = ['quickstart'];
    renderDocsPage('zh', '/docs/quickstart');

    await act(async () => {
      h.pending.zh[0].resolve({ quickstart: 'zh quickstart' });
    });

    openSearch();
    typeQuery('english-only');
    typeQuery('english-only ');
    expect(screen.getByText(zh['docs.search.loading'])).toBeTruthy();

    await act(async () => {
      h.pending.en[0].resolve({ installation: 'english-only body' });
    });

    expect(screen.getByRole('button', { name: /installation/ })).toBeTruthy();
    expect(screen.queryByText(zh['docs.search.loading'])).toBeNull();
    expect(h.loadCalls).toEqual(['zh', 'en']);
  });

  it('keeps the retry attempt through query edits and still offers reload after a second failure', async () => {
    h.available.zh = ['quickstart'];
    renderDocsPage('zh', '/docs/quickstart');

    await act(async () => {
      h.pending.zh[0].resolve({ quickstart: 'zh quickstart' });
    });

    openSearch();
    typeQuery('english-only');
    await act(async () => {
      h.pending.en[0].reject(new Error('Failed to fetch dynamically imported module: /en.js'));
    });
    expect(screen.getByText(zh['docs.search.loadError'])).toBeTruthy();
    expect(screen.queryByRole('button', { name: zh['error.reload'] })).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: zh['docs.content.retry'] }));
    typeQuery('english-only extra');

    await act(async () => {
      h.pending.en[1].reject(new Error('Failed to fetch dynamically imported module: /en.js'));
    });

    expect(screen.getByText(zh['docs.search.loadError'])).toBeTruthy();
    expect(screen.getByRole('button', { name: zh['error.reload'] })).toBeTruthy();
    expect(h.loadCalls.filter(c => c === 'en').length).toBe(2);
  });

  it('reattaches the in-flight fallback after the query is cleared and re-entered', async () => {
    h.available.zh = ['quickstart'];
    renderDocsPage('zh', '/docs/quickstart');

    await act(async () => {
      h.pending.zh[0].resolve({ quickstart: 'zh quickstart' });
    });

    openSearch();
    typeQuery('english-only');
    typeQuery('');
    typeQuery('english');
    expect(h.loadCalls.filter(c => c === 'en').length).toBe(1);

    await act(async () => {
      h.pending.en[0].resolve({ installation: 'english body' });
    });

    expect(screen.getByRole('button', { name: /installation/ })).toBeTruthy();
    expect(screen.queryByText(zh['docs.search.loading'])).toBeNull();
  });

  it('keeps the retry attempt through article changes and still offers reload after a second failure', async () => {
    h.available.zh = [];
    renderDocsPage('zh', '/docs/installation');

    await act(async () => {
      h.pending.zh[0].resolve({});
    });
    await act(async () => {
      h.pending.en[0].reject(new Error('Failed to fetch dynamically imported module: /en.js'));
    });
    expect(screen.getByRole('alert')).toBeTruthy();
    expect(screen.queryByRole('button', { name: zh['error.reload'] })).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: zh['docs.content.retry'] }));
    fireEvent.click(screen.getAllByText(zh['docs.sidebar.configuration'])[0]);

    await act(async () => {
      h.pending.en[1].reject(new Error('Failed to fetch dynamically imported module: /en.js'));
    });

    expect(screen.getByRole('alert')).toBeTruthy();
    expect(screen.getByRole('button', { name: zh['error.reload'] })).toBeTruthy();
    expect(h.loadCalls.filter(c => c === 'en').length).toBe(2);
  });

  it('reattaches a delayed English bundle after leaving and returning to an article', async () => {
    h.available.zh = ['quickstart'];
    renderDocsPage('zh', '/docs/installation');

    await act(async () => {
      h.pending.zh[0].resolve({ quickstart: 'zh quickstart' });
    });
    expect(h.loadCalls).toEqual(['zh', 'en']);

    fireEvent.click(screen.getAllByText(zh['docs.sidebar.quickstart'])[0]);
    fireEvent.click(screen.getAllByText(zh['docs.sidebar.installation'])[0]);

    await act(async () => {
      h.pending.en[0].resolve({ installation: 'en installation body' });
    });

    await waitFor(() => {
      expect(screen.getByTestId('markdown').getAttribute('data-content')).toBe('en installation body');
    });
    expect(h.loadCalls.filter(c => c === 'en').length).toBe(1);
    expect(screen.queryByRole('button', { name: zh['docs.content.retry'] })).toBeNull();
  });

  it('shows the current fallback error and retries after changing articles', async () => {
    h.available.zh = [];
    renderDocsPage('zh', '/docs/installation');

    await act(async () => {
      h.pending.zh[0].resolve({});
    });
    fireEvent.click(screen.getAllByText(zh['docs.sidebar.configuration'])[0]);

    await act(async () => {
      h.pending.en[0].reject(new Error('en fallback failed'));
    });
    expect(screen.getByRole('alert')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: zh['docs.content.retry'] }));
    await act(async () => {
      h.pending.en[1].resolve({ configuration: 'current configuration body' });
    });

    await waitFor(() => {
      expect(screen.getByTestId('markdown').getAttribute('data-content')).toBe('current configuration body');
    });
  });

  it('keeps the fragment and scrolls after a fallback Retry succeeds', async () => {
    h.available.zh = ['quickstart'];
    renderDocsPage('zh', '/docs/quickstart');

    await act(async () => {
      h.pending.zh[0].resolve({
        quickstart: '[Installation](../installation/#intro)',
      });
    });

    fireEvent.click(screen.getByRole('link', { name: 'Installation' }));
    expect(screen.getByTestId('location').textContent).toBe('/docs/installation#intro');

    await act(async () => {
      h.pending.en[0].reject(new Error('en fallback failed'));
    });
    fireEvent.click(screen.getByRole('button', { name: zh['docs.content.retry'] }));

    await act(async () => {
      h.pending.en[1].resolve({ installation: '## Intro\n\ninstallation body' });
    });

    await waitFor(() => {
      expect(scrollIntoView).toHaveBeenCalledTimes(1);
    });
    expect(screen.getByTestId('location').textContent).toBe('/docs/installation#intro');
  });
  it('preserves delayed internal fragments through fallback navigation and history', async () => {
    h.available.zh = ['quickstart'];
    renderDocsPage('zh', '/docs/quickstart');

    await act(async () => {
      h.pending.zh[0].resolve({
        quickstart: '[Installation](../installation/#intro)',
      });
    });

    fireEvent.click(screen.getByRole('link', { name: 'Installation' }));
    expect(screen.getByTestId('location').textContent).toBe('/docs/installation#intro');
    expect(h.loadCalls).toEqual(['zh', 'en']);

    await new Promise(resolve => setTimeout(resolve, 20));
    expect(scrollIntoView).not.toHaveBeenCalled();

    await act(async () => {
      h.pending.en[0].resolve({ installation: '## Intro\n\ninstallation body' });
    });

    await waitFor(() => {
      expect(scrollIntoView).toHaveBeenCalledTimes(1);
    });

    fireEvent.click(screen.getByTestId('go-back'));
    await waitFor(() => {
      expect(screen.getByTestId('location').textContent).toBe('/docs/quickstart');
    });

    fireEvent.click(screen.getByTestId('go-forward'));
    await waitFor(() => {
      expect(screen.getByTestId('location').textContent).toBe('/docs/installation#intro');
    });
    await waitFor(() => {
      expect(scrollIntoView).toHaveBeenCalledTimes(2);
    });
  });
  it('search in a partial locale loads the English fallback and covers English entries', async () => {
    h.available.zh = ['quickstart'];
    renderDocsPage('zh', '/docs/quickstart');

    await act(async () => {
      h.pending.zh[0].resolve({ quickstart: 'zh quickstart' });
    });

    openSearch();
    typeQuery('english-only');

    // The query needs English coverage for the partial locale, so the search
    // reports loading until the fallback arrives.
    expect(screen.getByText(zh['docs.search.loading'])).toBeTruthy();
    expect(h.loadCalls).toEqual(['zh', 'en']);

    await act(async () => {
      h.pending.en[0].resolve({ installation: 'english-only body' });
    });

    expect(screen.getByRole('button', { name: /installation/ })).toBeTruthy();
    expect(screen.queryByText(zh['docs.search.loading'])).toBeNull();
  });

  it('does not request English for fully translated pages without a query', async () => {
    h.available.zh = ['quickstart', 'installation'];
    renderDocsPage('zh', '/docs/quickstart');

    await act(async () => {
      h.pending.zh[0].resolve({ quickstart: 'zh quickstart' });
    });

    // Give any speculative fallback effect a chance to fire.
    await act(async () => {});

    expect(h.loadCalls).toEqual(['zh']);
    expect(screen.getByTestId('markdown').getAttribute('data-content')).toBe('zh quickstart');
  });

  /* ─── Asynchronous navigation ─── */

  it('scrolls to the URL fragment only after the content renders', async () => {
    renderDocsPage('en', '/docs/quickstart#intro');

    expect(scrollIntoView).not.toHaveBeenCalled();

    await act(async () => {
      h.pending.en[0].resolve({ quickstart: '## Intro\n\nintro body' });
    });

    await waitFor(() => {
      expect(scrollIntoView).toHaveBeenCalledTimes(1);
    });
  });

  it('waits for diagrams above the requested section to finish laying out', async () => {
    let finish!: (value: { svg: string }) => void;
    renderDiagram.mockReturnValueOnce(new Promise(resolve => { finish = resolve; }));
    renderDocsPage('en', '/docs/architecture#review-rounds');
    await act(async () => {
      h.pending.en[0].resolve({ architecture: '~~~mermaid\ngraph TD\nA --> B\n~~~\n\n### Rounds {#review-rounds}' });
    });
    await waitFor(() => expect(renderDiagram).toHaveBeenCalled());
    expect(scrollIntoView).not.toHaveBeenCalled();
    await act(async () => finish({ svg: '<svg></svg>' }));
    expect(scrollIntoView.mock.contexts).toEqual([screen.getByRole('heading', { name: 'Rounds' })]);
  });

  it('highlights the first visible heading when a section and its subsection share the viewport', async () => {
    renderDocsPage('en');
    await act(async () => {
      h.pending.en[0].resolve({ quickstart: '## Section\n\n### Subsection' });
    });
    const section = screen.getByRole('heading', { name: 'Section' });
    const subsection = screen.getByRole('heading', { name: 'Subsection' });
    act(() => updateIntersections([
      { target: section, isIntersecting: true },
      { target: subsection, isIntersecting: true },
    ]));
    expect(screen.getByRole('link', { current: 'location' })).toHaveTextContent('Section');
    act(() => updateIntersections([{ target: section, isIntersecting: false }]));
    expect(screen.getByRole('link', { current: 'location' })).toHaveTextContent('Subsection');
  });

  it('links the TOC and same-page links to the URL, including repeat clicks and history', async () => {
    renderDocsPage('en', '/docs/quickstart?from=search');

    await act(async () => {
      h.pending.en[0].resolve({ quickstart: '## Intro {#start}\n\n[More](#details)\n\n## Details' });
    });

    const intro = screen.getByRole('link', { name: 'Intro' });
    expect(intro).toHaveAttribute('href', '/docs/quickstart?from=search#start');
    expect(screen.getByRole('link', { name: 'Details' })).toHaveAttribute('href', '/docs/quickstart?from=search#details');
    fireEvent.click(intro);
    await waitFor(() => expect(scrollIntoView.mock.contexts[0]).toBe(document.getElementById('start')));
    const more = screen.getByRole('link', { name: 'More' });
    fireEvent.click(more);
    expect(screen.getByTestId('location')).toHaveTextContent('/docs/quickstart?from=search#details');
    await waitFor(() => expect(scrollIntoView.mock.contexts[1]).toBe(document.getElementById('details')));
    fireEvent.click(more);
    await waitFor(() => expect(scrollIntoView.mock.contexts[2]).toBe(document.getElementById('details')));
    fireEvent.click(screen.getByTestId('go-back'));
    await waitFor(() => expect(scrollIntoView.mock.contexts[3]).toBe(document.getElementById('start')));
  });

  it('leaves modified fragment clicks to the browser while resolving legacy relative paths', async () => {
    renderDocsPage('en');
    await act(async () => {
      h.pending.en[0].resolve({
        quickstart: '[Here](#intro) [There](/docs/installation#intro) [Guide](../installation/)',
        installation: '## Intro {#intro}',
      });
    });
    const intercepted: boolean[] = [];
    for (const name of ['Here', 'There', 'Guide']) {
      document.addEventListener('click', event => {
        intercepted.push(event.defaultPrevented);
        event.preventDefault();
      }, { once: true });
      fireEvent.click(screen.getByRole('link', { name }), { ctrlKey: true });
    }
    expect(intercepted).toEqual([false, false, true]);
    expect(screen.getByTestId('location').textContent).toBe('/docs/installation');
  });

  it.each([
    ['ru', '-2'],
    ['zh', encodeURIComponent('过滤与规则')], // allow-non-english: historical Chinese FAQ bookmark
  ] as const)('replaces the old %s fragment before switching language without adding a history entry', async (language, id) => {
    h.available[language] = ['faq'];
    h.available.ja = ['faq'];
    renderDocsPage(language, ['/docs/quickstart', `/docs/faq?from=mail#${id}`]);

    await act(async () => {
      h.pending[language][0].resolve({ faq: '## Original {#filtering-rules}' });
    });
    const first = screen.getByRole('heading', { name: 'Original' });
    await waitFor(() => expect(scrollIntoView.mock.contexts[0]).toBe(first));
    expect(screen.getByTestId('location')).toHaveTextContent('/docs/faq?from=mail#filtering-rules');

    fireEvent.click(screen.getByTestId('switch-ja'));
    await act(async () => {
      h.pending.ja[0].resolve({ faq: '## Moved\n\n## Renamed {#filtering-rules}' });
    });
    const second = screen.getByRole('heading', { name: 'Renamed' });
    await waitFor(() => expect(scrollIntoView.mock.contexts[1]).toBe(second));
    expect(screen.getByTestId('location')).toHaveTextContent('/docs/faq?from=mail#filtering-rules');
    fireEvent.click(screen.getByTestId('go-back'));
    expect(screen.getByTestId('location').textContent).toBe('/docs/quickstart');
  });

  it('browser back and forward re-render content without reloading the language', async () => {
    renderDocsPage('en');

    await act(async () => {
      h.pending.en[0].resolve({ quickstart: 'quickstart body', installation: 'installation body' });
    });
    expect(screen.getByTestId('markdown').getAttribute('data-content')).toBe('quickstart body');

    fireEvent.click(screen.getAllByText('Installation')[0]);
    await waitFor(() => {
      expect(screen.getByTestId('markdown').getAttribute('data-content')).toBe('installation body');
    });

    fireEvent.click(screen.getByTestId('go-back'));
    await waitFor(() => {
      expect(screen.getByTestId('markdown').getAttribute('data-content')).toBe('quickstart body');
    });

    fireEvent.click(screen.getByTestId('go-forward'));
    await waitFor(() => {
      expect(screen.getByTestId('markdown').getAttribute('data-content')).toBe('installation body');
    });

    expect(h.loadCalls.filter(c => c === 'en').length).toBe(1);
  });
});
