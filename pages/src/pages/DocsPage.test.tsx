// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import React from 'react';
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, screen, fireEvent, act, waitFor, cleanup, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter, Routes, Route, useNavigate, useLocation } from 'react-router-dom';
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
  mobile: false,
  pending: {} as Record<string, { resolve: (docs: Record<string, string>) => void; reject: (err: unknown) => void }[]>,
  loadCalls: [] as string[],
  cache: {} as Record<string, Record<string, string>>,
  inFlight: {} as Record<string, Promise<Record<string, string>> | undefined>,
  available: {} as Record<string, string[]>,
}));

vi.mock('../content/docs', async importOriginal => ({
  ...(await importOriginal<typeof import('../content/docs')>()),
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
}));

vi.mock('../components/Navbar', () => ({ default: () => <nav data-testid="navbar" /> }));
vi.mock('../components/Footer', () => ({ default: () => <footer data-testid="footer" /> }));
/* Renders headings and links with the IDs and hrefs used by the real renderer so
 * fragment navigation tests exercise the delegated click path. */
vi.mock('../components/MarkdownRenderer', () => ({
  default: ({ content }: { content: string }) => {
    const lines = content.split('\n');
    return (
      <div data-testid="markdown" data-content={content}>
        {lines
          .filter(line => line.startsWith('## '))
          .map(line => {
            const text = line.slice(3).trim();
            return <h2 key={text} id={text.toLowerCase().replace(/[^a-z0-9]+/g, '-')}>{text}</h2>;
          })}
        {lines
          .filter(line => line.startsWith('['))
          .map(line => {
            const match = line.match(/^\[([^\]]+)\]\(([^)]+)\)$/);
            if (!match) return null;
            return <a key={line} href={match[2]}>{match[1]}</a>;
          })}
      </div>
    );
  },
}));
vi.mock('../hooks/useResponsive', () => ({ useResponsive: () => ({ isMobile: h.mobile }) }));

function SwitchLangButton({ to }: { to: Language }) {
  const { setLanguage } = useTranslation();
  return <button data-testid={`switch-${to}`} onClick={() => setLanguage(to)} />;
}

const ALL_TEST_SLUGS = ['quickstart', 'installation'];

function resetFixtures() {
  h.mobile = false;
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
        <Routes>
          <Route path="/docs/:slug" element={<DocsPage />} />
        </Routes>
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

beforeEach(() => {
  window.localStorage.clear();
  window.scrollTo = () => {};
  resetFixtures();
  if (!window.requestAnimationFrame) {
    window.requestAnimationFrame = ((cb: FrameRequestCallback) =>
      setTimeout(() => cb(performance.now()), 0)) as unknown as typeof requestAnimationFrame;
    window.cancelAnimationFrame = clearTimeout as unknown as typeof cancelAnimationFrame;
  }
  Element.prototype.scrollIntoView = scrollIntoView;
  class IntersectionObserverStub {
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
    const integrations = screen.getByText(en['docs.sidebar.integrations']).closest('section');
    expect(integrations?.querySelector('a')).toHaveAttribute('href', '/docs/coding-agents');
    expect(screen.queryByRole('button', { name: /Telemetry/ })).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: /^Agent Skills\s*›$/ }));
    expect(screen.getByTestId('location').textContent).toBe('/docs/agent-skill');
  });

  it('lets readers open a parent guide or expand its children independently', () => {
    renderDocsPage();
    expect(screen.queryByRole('link', { name: /ChatGPT/ })).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Model Configuration' }));
    expect(screen.getByRole('link', { name: /ChatGPT/ })).toHaveAttribute('href', '/docs/chatgpt-preview');
    expect(screen.getByTestId('location')).toHaveTextContent('/docs/quickstart');
    fireEvent.click(screen.getByRole('link', { name: 'Model Configuration' }));
    expect(screen.getByTestId('location')).toHaveTextContent('/docs/configuration');
  });

  it('opens the right group for deep links and exposes navigation and search on mobile', () => {
    h.mobile = true;
    renderDocsPage('en', '/docs/tools');
    fireEvent.click(screen.getByRole('button', { name: 'Docs' }));
    expect(screen.getByRole('button', { name: 'Developer Guide' })).toHaveAttribute('aria-expanded', 'true');
    expect(screen.getByRole('link', { name: 'Contributing' })).toHaveAttribute('href', '/docs/contributing');
    expect(screen.getByRole('link', { name: 'Architecture' })).toHaveAttribute('href', '/docs/architecture');
    const tools = screen.getByRole('link', { name: 'Built-in Tools' });
    expect(tools).toHaveAttribute('href', '/docs/tools');
    expect(tools).toHaveAttribute('aria-current', 'page');
    expect(screen.queryByRole('link', { name: 'Telemetry' })).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole('link', { name: 'Code Scan' }));
    expect(screen.getByTestId('location')).toHaveTextContent('/docs/scan');
    expect(screen.getByRole('button', { name: 'Docs' })).toHaveAttribute('aria-expanded', 'false');
    fireEvent.click(screen.getByRole('button', { name: en['docs.search.placeholder'] }));
    expect(screen.getByRole('textbox')).toBeInTheDocument();
  });

  it('defaults to agents and keeps the CLI tab in the URL, history, TOC and language switch', async () => {
    renderDocsPage();
    const quickstart = 'Intro\n<!-- agent -->\n## Agents\n<!-- cli -->\n## Terminal';
    await act(async () => { h.pending.en[0].resolve({ quickstart }); });
    expect(screen.getByRole('tab', { name: 'Coding Agents' })).toHaveAttribute('aria-selected', 'true');
    fireEvent.keyDown(screen.getByRole('tab', { name: 'Coding Agents' }), { key: 'ArrowRight' });
    expect(screen.getByTestId('location')).toHaveTextContent('/docs/quickstart?mode=cli');
    expect(screen.getByRole('button', { name: 'Terminal' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Agents' })).not.toBeInTheDocument();
    fireEvent.click(screen.getByTestId('switch-zh'));
    await act(async () => { h.pending.zh[0].resolve({ quickstart }); });
    expect(screen.getByRole('tab', { name: 'CLI' })).toHaveAttribute('aria-selected', 'true');
    fireEvent.click(screen.getByTestId('go-back'));
    expect(screen.getByRole('tabpanel')).toHaveTextContent('Agents');
  });

  it('ignores duplicate tab selections and keeps parameters and focus across real switches', async () => {
    const user = userEvent.setup();
    const bookmark = '/docs/quickstart?source=home&mode=agent#agents';
    renderDocsPage('en', ['/docs/installation', bookmark]);
    const quickstart = 'Intro\n<!-- agent -->\n## Agents\n<!-- cli -->\n## Terminal';
    await act(async () => { h.pending.en[0].resolve({ quickstart, installation: 'Install' }); });
    const agent = screen.getByRole('tab', { name: 'Coding Agents' });
    const cli = screen.getByRole('tab', { name: 'CLI' });
    const location = screen.getByTestId('location');
    await user.click(agent);
    await user.keyboard('{Home}');
    expect(location.textContent).toBe(bookmark);
    await user.keyboard('{ArrowRight}');
    expect(cli).toHaveFocus();
    expect(location.textContent).toBe('/docs/quickstart?source=home&mode=cli');
    await user.click(cli);
    await user.keyboard('{End}');
    fireEvent.click(screen.getByTestId('go-back'));
    expect(location.textContent).toBe(bookmark);
    expect(agent).toHaveFocus();
    fireEvent.click(screen.getByTestId('go-back'));
    expect(location.textContent).toBe('/docs/installation');
    fireEvent.click(screen.getByTestId('go-forward'));
    expect(location.textContent).toBe(bookmark);
    await user.click(screen.getByRole('tab', { name: 'CLI' }));
    await user.keyboard('{ArrowLeft}');
    expect(screen.getByRole('tab', { name: 'Coding Agents' })).toHaveFocus();
    await user.tab();
    expect(screen.getByRole('tabpanel')).toHaveFocus();
  });

  it('keeps manual expansions while automatic ones follow the current page', async () => {
    const user = userEvent.setup();
    renderDocsPage('en', '/docs/cli-reference');
    const reference = screen.getByRole('button', { name: 'Reference' });
    const agents = screen.getByRole('button', { name: 'Coding Agents' });
    expect(reference).toHaveAttribute('aria-expanded', 'true');
    await user.click(agents);
    await user.click(screen.getByRole('link', { name: 'Code Review' }));
    expect(reference).toHaveAttribute('aria-expanded', 'false');
    expect(agents).toHaveAttribute('aria-expanded', 'true');
    await user.click(reference);
    await user.click(screen.getByRole('link', { name: 'Telemetry' }));
    await user.click(screen.getByRole('link', { name: 'Code Scan' }));
    expect(reference).toHaveAttribute('aria-expanded', 'true');
    await user.click(reference);
    fireEvent.click(screen.getByTestId('go-back'));
    expect(screen.getByRole('link', { name: 'Telemetry' })).toHaveAttribute('aria-current', 'page');
  });

  it('closes mobile navigation on Escape and focuses the destination after a delayed fallback', async () => {
    const user = userEvent.setup();
    h.mobile = true;
    h.available.zh = ['quickstart'];
    renderDocsPage('zh');
    await act(async () => { h.pending.zh[0].resolve({ quickstart: 'Start' }); });
    const menu = screen.getByRole('button', { name: zh['navbar.docs'] });
    const panel = document.getElementById(menu.getAttribute('aria-controls')!);
    await user.click(menu);
    expect(panel).toBeVisible();
    screen.getByRole('link', { name: zh['docs.sidebar.installation'] }).focus();
    await user.keyboard('{Escape}');
    expect(menu).toHaveFocus();
    expect(panel).not.toBeVisible();
    await user.keyboard('{Enter}');
    screen.getByRole('link', { name: zh['docs.sidebar.installation'] }).focus();
    await user.keyboard('{Enter}');
    expect(menu).toHaveAttribute('aria-expanded', 'false');
    await act(async () => { h.pending.en[0].resolve({ installation: 'Install' }); });
    expect(screen.getByRole('heading', { level: 1, name: 'Title: Install' })).toHaveFocus();
  });

  it('leaves focus in a reopened menu when a pending document arrives', async () => {
    h.mobile = true;
    const user = userEvent.setup();
    renderDocsPage();
    const menu = screen.getByRole('button', { name: 'Docs' });
    await user.click(menu);
    await user.click(screen.getByRole('link', { name: 'Code Review' }));
    await user.click(menu);
    const installation = screen.getByRole('link', { name: 'Installation' });
    installation.focus();
    await act(async () => { h.pending.en[0].resolve({ review: 'Review' }); });
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('Title: Review');
    expect(installation).toHaveFocus();
  });

  it.each([false, true])('focuses a failed destination and respects focus changes during retry (move: %s)', async move => {
    h.mobile = true;
    const user = userEvent.setup();
    renderDocsPage('vi');
    await act(async () => { h.pending.vi[0].resolve({}); });
    const menu = screen.getByRole('button', { name: vietnamese['navbar.docs'] });
    await user.click(menu);
    screen.getByRole('link', { name: vietnamese['docs.sidebar.installation'] }).focus();
    await user.keyboard('{Enter}');
    await act(async () => { h.pending.en[0].reject(new Error('fallback failed')); });
    expect(screen.getByRole('button', { name: vietnamese['docs.content.retry'] })).toHaveFocus();
    await user.keyboard('{Enter}');
    if (move) await user.click(menu);
    await act(async () => { h.pending.en[1].resolve({ installation: 'Install' }); });
    const title = screen.getByRole('heading', { level: 1, name: 'Title: Install' });
    expect(move ? menu : title).toHaveFocus();
  });

  it.each([false, true])('restores focus to the search trigger on Escape (mobile: %s)', async mobile => {
    h.mobile = mobile;
    const user = userEvent.setup();
    renderDocsPage();
    const trigger = screen.getByRole('button', { name: /Search/ });
    await user.click(trigger);
    expect(screen.getByRole('textbox')).toHaveFocus();
    await user.keyboard('{Escape}');
    expect(trigger).toHaveFocus();
    const origin = screen.getByRole('button', { name: mobile ? 'Docs' : 'Reference' });
    origin.focus();
    openSearch();
    expect(screen.getByRole('textbox')).toHaveFocus();
    await user.keyboard('{Escape}');
    expect(origin).toHaveFocus();
  });

  it('returns focus to the opener on backdrop dismissal but not on result selection', async () => {
    const user = userEvent.setup();
    renderDocsPage();
    await act(async () => { h.pending.en[0].resolve({ installation: 'Install' }); });
    const trigger = screen.getByRole('button', { name: /Search/ });
    await user.click(trigger);
    await user.click(screen.getByRole('dialog'));
    expect(trigger).toHaveFocus();
    await user.click(trigger);
    typeQuery('Install');
    await user.click(within(screen.getByRole('dialog')).getByRole('button'));
    expect(screen.getByRole('heading', { level: 1, name: 'Title: Install' })).toHaveFocus();
  });

  it.each([false, true])('returns focus to the replacement search button after resizing (mobile: %s)', async mobile => {
    h.mobile = mobile;
    const user = userEvent.setup();
    renderDocsPage();
    const original = screen.getByRole('button', { name: /Search/ });
    await user.click(original);
    h.mobile = !mobile;
    typeQuery('query');
    expect(original).not.toBeInTheDocument();
    await user.keyboard(mobile ? '{Control>}k{/Control}' : '{Escape}');
    expect(screen.getByRole('button', { name: /Search/ })).toHaveFocus();
  });

  it('keeps keyboard focus and the selected result inside the search dialog', async () => {
    const user = userEvent.setup();
    renderDocsPage();
    await act(async () => { h.pending.en[0].resolve({ quickstart: 'match', installation: 'match' }); });
    openSearch();
    const input = screen.getByRole('textbox');
    await user.tab();
    expect(input).toHaveFocus();
    typeQuery('match');
    const last = screen.getByRole('button', { name: /installation/ });
    await user.keyboard('{ArrowDown}');
    expect(scrollIntoView.mock.contexts[scrollIntoView.mock.calls.length - 1]).toBe(last);
    await user.tab({ shift: true });
    expect(last).toHaveFocus();
    await user.tab();
    expect(input).toHaveFocus();
  });

  it.each([false, true])('only overrides keyboard selection when the mouse moves (move: %s)', async move => {
    const user = userEvent.setup();
    renderDocsPage();
    await act(async () => { h.pending.en[0].resolve({ quickstart: 'match', installation: 'match' }); });
    openSearch();
    typeQuery('match');
    await user.keyboard('{ArrowDown}');
    const first = within(screen.getByRole('dialog')).getByRole('button', { name: /quickstart/ });
    fireEvent.mouseOver(first);
    if (move) fireEvent.mouseMove(first);
    await user.keyboard('{Enter}');
    expect(screen.getByTestId('location').textContent).toBe(move ? '/docs/quickstart' : '/docs/installation');
  });

  it('scrolls for arrow keys but not when hovering results, and resets on a new query', async () => {
    const user = userEvent.setup();
    renderDocsPage();
    await act(async () => { h.pending.en[0].resolve({ quickstart: 'match', installation: 'match' }); });
    openSearch();
    typeQuery('mat');
    const [first, second] = within(screen.getByRole('dialog')).getAllByRole('button');
    const list = first.parentElement!;
    list.scrollTop = 100;
    scrollIntoView.mockClear();
    fireEvent.mouseMove(second);
    expect(scrollIntoView).not.toHaveBeenCalled();
    expect(list.scrollTop).toBe(100);
    await user.keyboard('{ArrowUp}');
    expect(scrollIntoView.mock.contexts).toEqual([first]);
    typeQuery('match');
    expect(list.scrollTop).toBe(0);
    expect(scrollIntoView).toHaveBeenCalledTimes(1);
  });

  it('keeps the fallback error above local matches visible until keyboard navigation', async () => {
    h.available.zh = ['quickstart'];
    const user = userEvent.setup();
    renderDocsPage('zh');
    await act(async () => { h.pending.zh[0].resolve({ quickstart: 'local match' }); });
    openSearch();
    typeQuery('match');
    const dialog = within(screen.getByRole('dialog'));
    const result = dialog.getByRole('button', { name: /quickstart/ });
    const list = result.parentElement!;
    list.scrollTop = 60;
    await act(async () => { h.pending.en[0].reject(new Error('fallback failed')); });
    expect(dialog.getByRole('button', { name: zh['docs.content.retry'] })).toBeVisible();
    expect(list.scrollTop).toBe(0);
    expect(scrollIntoView).not.toHaveBeenCalled();
    await user.keyboard('{ArrowDown}');
    expect(scrollIntoView.mock.contexts).toEqual([result]);
  });

  it('closes the mobile menu when a keyboard search switches tabs on the same page', async () => {
    h.mobile = true;
    const user = userEvent.setup();
    renderDocsPage();
    const quickstart = 'Intro\n<!-- agent -->\n## Agents\n<!-- cli -->\n## Terminal';
    await act(async () => { h.pending.en[0].resolve({ quickstart }); });
    const menu = screen.getByRole('button', { name: 'Docs' });
    await user.click(menu);
    openSearch();
    await user.keyboard('{Escape}');
    expect(menu).toHaveAttribute('aria-expanded', 'true');
    openSearch();
    typeQuery('Terminal');
    await user.keyboard('{Enter}');
    expect(menu).toHaveAttribute('aria-expanded', 'false');
    expect(screen.getByRole('heading', { level: 1 })).toHaveFocus();
    expect(screen.getByRole('tabpanel')).toHaveTextContent('Terminal');
  });

  it.each([false, true])('opens the CLI tab from a Vietnamese fallback search (mobile: %s)', async mobile => {
    h.mobile = mobile;
    const user = userEvent.setup();
    renderDocsPage('vi', '/docs/installation');
    await act(async () => { h.pending.vi[0].resolve({}); });
    if (mobile) await user.click(screen.getByRole('button', { name: vietnamese['docs.search.placeholder'] }));
    else openSearch();
    typeQuery('ocr review --preview');
    const quickstart = 'Intro\n<!-- agent -->\n## Agents\n<!-- cli -->\n## Terminal\nocr review --preview';
    await act(async () => { h.pending.en[0].resolve({ quickstart, installation: 'Install' }); });
    if (mobile) await user.click(screen.getByRole('button', { name: /quickstart/ }));
    else await user.keyboard('{Enter}');
    expect(screen.getByTestId('location').textContent).toBe('/docs/quickstart?mode=cli');
    expect(screen.getByRole('tab', { name: 'CLI' })).toHaveAttribute('aria-selected', 'true');
    expect(screen.getByRole('tabpanel')).toHaveTextContent('Terminal');
    expect(screen.getByRole('heading', { level: 1 })).toHaveFocus();
  });

  it('opens the CLI panel for a previously shared install heading', async () => {
    renderDocsPage('en', '/docs/quickstart#step-1-install-the-cli');
    const quickstart = 'Intro\n<!-- agent -->\n## Agents\n<!-- cli -->\n## Step 1 Install the CLI';
    await act(async () => { h.pending.en[0].resolve({ quickstart }); });
    expect(screen.getByRole('tab', { name: 'CLI' })).toHaveAttribute('aria-selected', 'true');
    await waitFor(() => expect(scrollIntoView).toHaveBeenCalled());
  });

  it('redirects a moved configuration bookmark to the same advanced heading', async () => {
    h.available.en.push('configuration', 'advanced-configuration');
    renderDocsPage('en', '/docs/configuration#timeouts');
    await act(async () => {
      h.pending.en[0].resolve({ configuration: '## Models', 'advanced-configuration': '## Timeouts' });
    });
    expect(screen.getByTestId('location')).toHaveTextContent('/docs/advanced-configuration#timeouts');
    expect(screen.getByRole('link', { name: 'Advanced Configuration' })).toHaveAttribute('aria-current', 'page');
    await waitFor(() => expect(scrollIntoView).toHaveBeenCalled());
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

  it('keeps keyboard focus inside search while retrying a failed language load', async () => {
    const user = userEvent.setup();
    renderDocsPage('en');

    await act(async () => {
      h.pending.en[0].reject(new Error('chunk load failed'));
    });

    openSearch();
    typeQuery('body');

    expect(screen.getByText('Search content failed to load.')).toBeTruthy();
    expect(screen.queryByText('No results found')).toBeNull();

    const dialog = within(screen.getByRole('dialog'));
    const input = dialog.getByRole('textbox');
    await user.tab();
    expect(dialog.getByRole('button', { name: 'Retry' })).toHaveFocus();
    await user.keyboard('{Enter}');
    expect(h.loadCalls.filter(c => c === 'en').length).toBe(2);
    expect(input).toHaveFocus();
    await user.tab();
    expect(input).toHaveFocus();
    await user.tab({ shift: true });
    expect(input).toHaveFocus();

    await act(async () => {
      h.pending.en[1].resolve({ quickstart: 'quickstart body' });
    });

    await user.tab();
    expect(dialog.getByRole('button', { name: /quickstart/ })).toHaveFocus();
    await user.tab();
    expect(input).toHaveFocus();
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
    expect(screen.queryByRole('status')).toBeNull();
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

  it('updates the page TOC after the content renders', async () => {
    renderDocsPage('en');

    await act(async () => {
      h.pending.en[0].resolve({ quickstart: '## Intro\n\nintro body\n\n## Details\n\ndetails body' });
    });

    expect(screen.getByRole('button', { name: 'Intro' })).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Details' })).toBeTruthy();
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
