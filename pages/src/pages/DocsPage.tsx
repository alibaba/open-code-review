// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import React, { useState, useEffect, useMemo, useCallback, useRef } from 'react';
import { useParams, useNavigate, useLocation } from 'react-router-dom';
import { useTranslation } from '../i18n';
import type { Language } from '../i18n/types';
import Navbar from '../components/Navbar';
import Footer from '../components/Footer';
import MarkdownRenderer from '../components/MarkdownRenderer';
import { DocsNavigation } from '../components/DocsNavigation';
import { QuickStartTabs } from '../components/QuickStartTabs';
import { splitQuickStart, type QuickStartMode } from '../content/docs/quickstart';
import { quickStartHref } from '../routes';
import { adjacentDocs, docHref, isDocSlug } from '../content/docs/navigation';
import { useResponsive } from '../hooks/useResponsive';
import { useCommandSearch, useSearchKeyboardNav } from '../hooks/useCommandSearch';
import { isChunkLoadError, reloadAfterChunkError } from '../components/ErrorBoundary';
import {
  getDocContent,
  getDocTitle,
  hasTranslation,
  isPartialLocale,
  loadLanguageContent,
  searchDocs,
  DocSlug,
  LoadedDocContent,
  LocalizedDocs,
} from '../content/docs';
import { extractHeadingInfo } from '../utils/headingId';
import { extractHeadings } from '../utils/extractHeadings';
import docContentsIcon from '../assets/icons/doc-contents.svg';
import searchIcon from '../assets/icons/icon-search.svg';
import '../styles/docs-markdown.css';

// marked percent-encodes non-ASCII hrefs; heading ids are raw text from
// generateHeadingId, so fragments must be decoded before lookup.
function decodeFragment(fragment: string): string {
  try {
    return decodeURIComponent(fragment);
  } catch {
    return fragment;
  }
}

function scrollToHeading(id: string) {
  const el = document.getElementById(id);
  if (!el) return false;
  el.closest('details')?.setAttribute('open', '');
  el.scrollIntoView({ behavior: 'smooth', block: 'start' });
  return true;
}

// Markdown renders a frame or more after navigation, so a fragment's heading
// may not exist yet. Retry across a few frames; the returned canceller stops a
// stale chain when navigation moves on.
function scrollToFragmentWhenReady(id: string): () => void {
  let frame = 0;
  let cancelled = false;
  const tryScroll = (attempts: number) => {
    if (cancelled) return;
    if (!scrollToHeading(id) && attempts < 10) {
      frame = requestAnimationFrame(() => tryScroll(attempts + 1));
    }
  };
  frame = requestAnimationFrame(() => tryScroll(0));
  return () => {
    cancelled = true;
    cancelAnimationFrame(frame);
  };
}

function keepSearchFocus(event: React.KeyboardEvent<HTMLDivElement>) {
  if (event.key !== 'Tab') return;
  const controls = event.currentTarget.querySelectorAll<HTMLElement>('input, button');
  const first = controls[0];
  const last = controls[controls.length - 1];
  if (event.target === (event.shiftKey ? first : last)) {
    event.preventDefault();
    (event.shiftKey ? last : first).focus();
  }
}

const DocsPage: React.FC = () => {
  const { slug: slugParam } = useParams<{ slug?: string }>();
  const navigate = useNavigate();
  const { hash, search, key } = useLocation();
  const titleRef = useRef<HTMLHeadingElement>(null);
  const retryRef = useRef<HTMLButtonElement>(null);
  const searchButtonRef = useRef<HTMLButtonElement>(null);
  const pendingFocus = useRef<{ slug: DocSlug; fromKey?: string } | null>(null);
  const activeSlug: DocSlug =
    slugParam && isDocSlug(slugParam) ? slugParam : 'quickstart';
  const [activeHeadingId, setActiveHeadingId] = useState<string>('');
  const [hoveredHeadingId, setHoveredHeadingId] = useState<string>('');
  const { t, language } = useTranslation();
  const { isMobile, isTablet } = useResponsive();

  type DocsLoadState =
    | { status: 'loading'; language: Language; attempt: number }
    | { status: 'ready'; content: LoadedDocContent }
    | { status: 'error'; language: Language; error: Error; attempt: number };

  /* Page and search share one English fallback bundle with its own retry state. */
  type EnglishFallbackState =
    | { status: 'idle' }
    | { status: 'loading'; attempt: number }
    | { status: 'ready'; docs: LocalizedDocs }
    | { status: 'error'; error: Error; attempt: number };

  const [docState, setDocState] = useState<DocsLoadState>(() => ({ status: 'loading', language, attempt: 0 }));
  const [mainRetry, setMainRetry] = useState<{ language: Language; count: number }>({ language, count: 0 });
  const [englishFallback, setEnglishFallback] = useState<EnglishFallbackState>({ status: 'idle' });
  const [fallbackRetry, setFallbackRetry] = useState(0);

  const loadedLanguage = docState.status === 'ready' ? docState.content.language : null;

  const loadedContent = useMemo<LoadedDocContent | null>(() => {
    if (docState.status !== 'ready') return null;
    return {
      language: docState.content.language,
      docs: docState.content.docs,
      english: englishFallback.status === 'ready' ? englishFallback.docs : undefined,
    };
  }, [docState, englishFallback]);

  const runDocsSearch = useCallback(
    (query: string) => (loadedContent ? searchDocs(query, loadedContent) : []),
    [loadedContent],
  );

  const {
    searchOpen, openSearch, dismissSearch, setSearchOpen,
    searchQuery, setSearchQuery,
    searchSelectedIdx, setSearchSelectedIdx,
    searchInputRef,
    searchResults,
  } = useCommandSearch(runDocsSearch, language, searchButtonRef);

  const resultsListRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    // Loading and retry messages precede local matches in a partial locale.
    if (resultsListRef.current && document.activeElement === searchInputRef.current) {
      resultsListRef.current.scrollTop = 0;
    }
  }, [searchInputRef, searchResults]);

  const fontFamily = 'PingFang SC, -apple-system, BlinkMacSystemFont, sans-serif';

  /* Ignore responses that arrive after a language switch or retry. */
  useEffect(() => {
    let cancelled = false;
    const attempt = mainRetry.language === language ? mainRetry.count : 0;
    setDocState({ status: 'loading', language, attempt });
    loadLanguageContent(language)
      .then(docs => {
        if (!cancelled) {
          setDocState({ status: 'ready', content: { language, docs } });
          if (language === 'en') {
            setEnglishFallback({ status: 'ready', docs });
          }
        }
      })
      .catch(error => {
        if (!cancelled) setDocState({ status: 'error', language, error, attempt });
      });
    return () => { cancelled = true; };
  }, [language, mainRetry.language, mainRetry.count]);

  const englishFallbackRef = useRef<EnglishFallbackState>(englishFallback);
  useEffect(() => {
    englishFallbackRef.current = englishFallback;
  }, [englishFallback]);

  const pageNeedsFallback =
    loadedLanguage !== null && loadedLanguage !== 'en' && !hasTranslation(activeSlug, loadedLanguage);
  const searchNeedsEnglish =
    loadedLanguage !== null && loadedLanguage !== 'en'
    && searchQuery.trim() !== '' && isPartialLocale(loadedLanguage);
  const fallbackDemanded = pageNeedsFallback || searchNeedsEnglish;

  /* Depend on fallback demand, not the query or slug: edits must not restart
   * a pending load or retry a failure. Cancel stale callbacks so they cannot
   * overwrite content loaded after switching to English. */
  useEffect(() => {
    if (!fallbackDemanded) return;
    const currentFallback = englishFallbackRef.current;
    if (currentFallback.status === 'ready') return;
    if (currentFallback.status === 'error' && currentFallback.attempt >= fallbackRetry) return;
    setEnglishFallback({ status: 'loading', attempt: fallbackRetry });
    let cancelled = false;
    loadLanguageContent('en')
      .then(docs => {
        if (!cancelled) setEnglishFallback({ status: 'ready', docs });
      })
      .catch(error => {
        if (!cancelled) setEnglishFallback({ status: 'error', error, attempt: fallbackRetry });
      });
    return () => { cancelled = true; };
  }, [fallbackDemanded, fallbackRetry]);

  /* "No results" is meaningful only after all required bundles have loaded. */
  let pageStatus: 'loading' | 'error' | 'ready';
  if (docState.status !== 'ready') {
    pageStatus = docState.status;
  } else if (pageNeedsFallback && englishFallback.status !== 'ready') {
    pageStatus = englishFallback.status === 'error' ? 'error' : 'loading';
  } else {
    pageStatus = 'ready';
  }

  const mainChunkError = docState.status === 'error' && isChunkLoadError(docState.error);
  const fallbackChunkError = englishFallback.status === 'error' && isChunkLoadError(englishFallback.error);
  const canReloadMainChunk = mainChunkError && docState.attempt > 0;
  const canReloadFallbackChunk = fallbackChunkError && englishFallback.attempt > 0;

  function retryContent() {
    if (docState.status === 'error') {
      setMainRetry({ language: docState.language, count: docState.attempt + 1 });
    } else if (englishFallback.status === 'error') {
      setFallbackRetry(englishFallback.attempt + 1);
    }
  }

  const reloadPageAfterChunkError = useCallback(() => {
    reloadAfterChunkError();
  }, []);

  let searchContentStatus: 'loading' | 'error' | 'ready';
  if (docState.status === 'loading') {
    searchContentStatus = 'loading';
  } else if (docState.status === 'error') {
    searchContentStatus = 'error';
  } else if (searchNeedsEnglish && englishFallback.status !== 'ready') {
    searchContentStatus = englishFallback.status === 'error' ? 'error' : 'loading';
  } else {
    searchContentStatus = 'ready';
  }

  const body = useMemo(
    () => (loadedContent ? getDocContent(activeSlug, loadedContent) : ''),
    [activeSlug, loadedContent],
  );
  const panels = useMemo(() => activeSlug === 'quickstart' ? splitQuickStart(body) : null, [activeSlug, body]);
  const requestedMode = new URLSearchParams(search).get('mode');
  const cliBookmark = !requestedMode && hash.startsWith('#step-');
  const mode = requestedMode === 'cli' || cliBookmark ? 'cli' : 'agent';
  const docContent = panels ? panels[mode] : body;
  const docTitle = useMemo(
    () => (loadedContent ? getDocTitle(activeSlug, loadedContent) : ''),
    [activeSlug, loadedContent],
  );
  const headings = useMemo(() => extractHeadings(docContent), [docContent]);

  useEffect(() => {
    const fragment = decodeFragment(hash.slice(1));
    if (!fragment || !docContent) return;
    if (activeSlug === 'quickstart' && fragment === 'step-3-test-connectivity') {
      navigate('/docs/configuration#verify-connectivity', { replace: true });
      return;
    }
    // Old bookmarks for moved configuration sections should still reach the same heading.
    if (loadedContent && (activeSlug === 'configuration' || activeSlug === 'installation')
      && !document.getElementById(fragment)) {
      const advanced = getDocContent('advanced-configuration', loadedContent);
      if (extractHeadingInfo(advanced).some(h => h.id === fragment)) {
        navigate(`/docs/advanced-configuration${hash}`, { replace: true });
        return;
      }
    }
    return scrollToFragmentWhenReady(fragment);
  }, [activeSlug, hash, docContent, loadedContent, navigate]);

  useEffect(() => {
    if (headings.length === 0) return;
    const observer = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) {
          if (entry.isIntersecting) {
            setActiveHeadingId(entry.target.id);
          }
        }
      },
      { rootMargin: '-80px 0px -60% 0px', threshold: 0 }
    );
    const els = headings.map(h => document.getElementById(h.id)).filter(Boolean) as HTMLElement[];
    els.forEach(el => observer.observe(el));
    return () => observer.disconnect();
  }, [headings]);

  const { prevDoc, nextDoc } = adjacentDocs(activeSlug);

  useEffect(() => {
    // Navigation changes the location key; retrying the same page does not.
    const target = pendingFocus.current;
    if (!target || key === target.fromKey) return;
    if (target.slug !== activeSlug || searchOpen) {
      pendingFocus.current = null;
      return;
    }
    if (pageStatus === 'loading') return;
    pendingFocus.current = null;
    if (pageStatus === 'error') retryRef.current?.focus();
    else titleRef.current?.focus({ preventScroll: true });
  }, [activeSlug, key, pageStatus, searchOpen]);

  const focusAfterNavigation = useCallback((slug: DocSlug) => {
    pendingFocus.current = { slug, fromKey: key };
  }, [key]);

  function cancelPendingFocus() {
    pendingFocus.current = null;
  }

  const navigateToDoc = useCallback((slug: DocSlug, options?: { replace?: boolean; mode?: QuickStartMode }) => {
    const href = slug === 'quickstart' && options?.mode ? quickStartHref(options.mode) : `/docs/${slug}`;
    navigate(href, { replace: options?.replace });
    window.scrollTo(0, 0);
  }, [navigate]);

  useEffect(() => {
    if (slugParam && !isDocSlug(slugParam)) {
      navigateToDoc('quickstart', { replace: true });
    }
  }, [slugParam, navigateToDoc]);

  /* Intercept clicks on internal doc links and convert to SPA navigation */
  const handleContentClick = useCallback((e: React.MouseEvent<HTMLElement>) => {
    if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    const target = e.target as HTMLElement;
    const anchor = target.closest('a') as HTMLAnchorElement | null;
    if (!anchor) return;
    const href = docHref(anchor.getAttribute('href') ?? '');
    if (href.startsWith('#')) {
      e.preventDefault();
      scrollToHeading(decodeFragment(href.slice(1)));
    } else if (href.startsWith('/docs/')) {
      e.preventDefault();
      navigate(href);
      if (!href.includes('#')) window.scrollTo(0, 0);
    }
  }, [navigate]);

  const handleSearchSelect = useCallback((slug: DocSlug) => {
    const result = searchResults.find(item => item.slug === slug);
    focusAfterNavigation(slug);
    navigateToDoc(slug, { mode: result?.mode });
    setSearchOpen(false);
  }, [focusAfterNavigation, navigateToDoc, searchResults, setSearchOpen]);

  /* Keyboard navigation in search modal */
  const moveSearchSelection = useCallback((index: number) => {
    setSearchSelectedIdx(index);
    resultsListRef.current?.querySelector(`[data-result-index="${index}"]`)?.scrollIntoView({ block: 'nearest' });
  }, [setSearchSelectedIdx]);

  const handleSearchKeyDown = useSearchKeyboardNav(
    searchResults, searchSelectedIdx, moveSearchSelection, handleSearchSelect,
  );

  return (
    <div
      onFocusCapture={cancelPendingFocus}
      onPointerDownCapture={cancelPendingFocus}
      style={{ minHeight: '100vh', background: '#000000', paddingTop: isMobile ? 56 : 72, fontFamily }}
    >
      <Navbar />
      <div className="docs-layout">
        <DocsNavigation
          activeSlug={activeSlug}
          mobile={isMobile}
          searchOpen={searchOpen}
          searchButtonRef={searchButtonRef}
          onSearch={openSearch}
          onMobileSelect={focusAfterNavigation}
        />

        {/* ─── Main content area ─── */}
        <main onClick={handleContentClick} style={{ display: 'flex', flex: 1, flexDirection: 'column', minWidth: 0, padding: isMobile ? '32px 20px 80px' : '40px 48px 80px' }}>
          {pageStatus === 'loading' && (
            <div role="status" style={{ padding: '96px 0', textAlign: 'center', color: 'rgba(255,255,255,0.4)', fontSize: 14, fontFamily }}>
              {t('docs.content.loading')}
            </div>
          )}
          {pageStatus === 'error' && (
            <div role="alert" style={{ padding: '96px 0', textAlign: 'center', fontSize: 14, fontFamily }}>
              <div style={{ color: 'rgba(255,255,255,0.6)', marginBottom: 16 }}>
                {t('docs.content.loadError')}
              </div>
              <button
                ref={retryRef}
                onClick={() => {
                  pendingFocus.current = { slug: activeSlug };
                  retryContent();
                }}
                style={{
                  background: 'rgba(43, 222, 94, 0.12)',
                  border: 'none',
                  borderRadius: 6,
                  color: '#2BDE5E',
                  cursor: 'pointer',
                  fontSize: 14,
                  fontFamily,
                  padding: '8px 20px',
                }}
              >
                {t('docs.content.retry')}
              </button>
              {(canReloadMainChunk || canReloadFallbackChunk) && (
                <button
                  onClick={reloadPageAfterChunkError}
                  style={{
                    background: 'none',
                    border: 'none',
                    color: '#2BDE5E',
                    cursor: 'pointer',
                    display: 'block',
                    fontSize: 14,
                    fontFamily,
                    margin: '16px auto 0',
                    padding: 0,
                    textDecoration: 'underline',
                  }}
                >
                  {t('error.reload')}
                </button>
              )}
            </div>
          )}
          {pageStatus === 'ready' && (
            <>
              {/* Doc title */}
              <h1 ref={titleRef} tabIndex={-1} style={{ fontSize: 28, fontWeight: 700, color: '#FFFFFF', margin: '0 0 32px 0', lineHeight: '36px', fontFamily }}>
                {docTitle}
              </h1>
              {/* Rendered markdown content */}
              {panels ? (
                <QuickStartTabs intro={panels.intro} mode={mode} content={docContent} />
              ) : <MarkdownRenderer resolveLink={docHref} content={docContent} />}

              <div className="docs-pagination">
                {prevDoc ? (
                  <button onClick={() => navigateToDoc(prevDoc.slug)}>‹ {t(prevDoc.labelKey)}</button>
                ) : <span />}
                {nextDoc && (
                  <button onClick={() => navigateToDoc(nextDoc.slug)}>{t(nextDoc.labelKey)} ›</button>
                )}
              </div>
            </>
          )}
        </main>

        {/* ─── Right sidebar: page TOC ─── */}
        {!isMobile && !isTablet && headings.length > 0 && (
          <div style={{
            position: 'sticky',
            top: 72,
            width: 220,
            flexShrink: 0,
            height: 'calc(100vh - 72px)',
            overflowY: 'auto',
            overflowX: 'hidden',
            paddingLeft: 20,
            paddingRight: 24,
            paddingTop: 40,
          }}>
            <div style={{ display: 'flex', alignItems: 'center', gap: 8, marginBottom: 16 }}>
              <img src={docContentsIcon} alt="" style={{ width: 20, height: 20 }} />
              <span style={{ fontSize: 14, fontWeight: 500, color: 'rgba(255,255,255,0.5)', letterSpacing: '0.05em', position: 'relative', top: 1 }}>
                {t('docs.toc')}
              </span>
            </div>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
              {headings.map((h, i) => {
                const isActive = h.id === activeHeadingId;
                const isHovered = h.id === hoveredHeadingId;
                return (
                  <button
                    key={i}
                    onClick={() => scrollToHeading(h.id)}
                    onMouseEnter={() => setHoveredHeadingId(h.id)}
                    onMouseLeave={() => setHoveredHeadingId('')}
                    style={{
                      background: 'none',
                      border: 'none',
                      cursor: 'pointer',
                      textAlign: 'left',
                      fontSize: 14,
                      fontFamily: 'PingFang SC, -apple-system, sans-serif',
                      fontWeight: isActive ? 500 : 400,
                      color: isActive ? '#2BDE5E' : isHovered ? 'rgba(255,255,255,0.85)' : 'rgba(255,255,255,0.5)',
                      lineHeight: '22px',
                      padding: 0,
                      paddingLeft: h.level === 3 ? 16 : 0,
                      transition: 'color 0.2s',
                    }}
                  >
                    {h.text}
                  </button>
                );
              })}
            </div>
          </div>
        )}
      </div>
      <Footer />

      {/* Search Modal */}
      {searchOpen && (
        <div
          className="docs-search fixed inset-0 z-[9999] flex h-dvh items-start justify-center bg-black/60 pb-2 pt-[min(120px,15vh)]"
          role="dialog"
          aria-modal="true"
          onKeyDown={keepSearchFocus}
          aria-label={t('docs.search.placeholder')}
          onClick={dismissSearch}
        >
          <div
            className="flex max-h-full flex-col"
            style={{
              width: 560,
              maxWidth: '90vw',
              background: '#141414',
              border: '1px solid rgba(255,255,255,0.12)',
              borderRadius: 12,
              overflow: 'hidden',
              boxShadow: '0 24px 48px rgba(0,0,0,0.4)',
            }}
            onClick={e => e.stopPropagation()}
          >
            {/* Search input */}
            <div style={{ display: 'flex', alignItems: 'center', padding: '12px 16px' }}>
              <img src={searchIcon} alt="" style={{ width: 16, height: 16, flexShrink: 0, opacity: 0.6 }} />
              <input
                ref={searchInputRef}
                type="text"
                value={searchQuery}
                onChange={e => setSearchQuery(e.target.value)}
                onKeyDown={handleSearchKeyDown}
                aria-label={t('docs.search.placeholder')}
                placeholder={t('docs.search.placeholder')}
                style={{
                  flex: 1,
                  marginLeft: 12,
                  background: 'transparent',
                  border: 'none',
                  color: '#ffffff',
                  fontSize: 14,
                  fontFamily,
                }}
              />
            </div>
            {/* Results — pending or failed content shows its own state instead
             * of a misleading "no results"; "no results" appears only once
             * every content the search depends on has arrived. */}
            <div ref={resultsListRef} className="docs-search-results" style={{ padding: searchQuery ? '8px 0' : '0' }}>
              {searchQuery && searchContentStatus === 'loading' && (
                <div style={{ padding: '24px 16px', textAlign: 'center', color: 'rgba(255,255,255,0.4)', fontSize: 14 }}>
                  {t('docs.search.loading')}
                </div>
              )}
              {searchQuery && searchContentStatus === 'error' && (
                <div style={{ padding: '24px 16px', textAlign: 'center', fontSize: 14 }}>
                  <span style={{ color: 'rgba(255,255,255,0.6)' }}>{t('docs.search.loadError')}</span>{' '}
                  <button
                    onClick={() => {
                      searchInputRef.current?.focus();
                      retryContent();
                    }}
                    style={{
                      background: 'none',
                      border: 'none',
                      color: '#2BDE5E',
                      cursor: 'pointer',
                      fontSize: 14,
                      fontFamily,
                      padding: 0,
                      textDecoration: 'underline',
                    }}
                  >
                    {t('docs.content.retry')}
                  </button>
                  {((docState.status === 'error' && isChunkLoadError(docState.error) && docState.attempt > 0)
                    || (searchNeedsEnglish && fallbackChunkError && englishFallback.attempt > 0)) && (
                    <button
                      onClick={reloadPageAfterChunkError}
                      style={{
                        background: 'none',
                        border: 'none',
                        color: '#2BDE5E',
                        cursor: 'pointer',
                        fontSize: 14,
                        fontFamily,
                        marginLeft: 12,
                        padding: 0,
                        textDecoration: 'underline',
                      }}
                    >
                      {t('error.reload')}
                    </button>
                  )}
                </div>
              )}
              {searchQuery && searchContentStatus === 'ready' && searchResults.length === 0 && (
                <div style={{ padding: '24px 16px', textAlign: 'center', color: 'rgba(255,255,255,0.4)', fontSize: 14 }}>
                  {t('docs.search.noResults')}
                </div>
              )}
              {searchResults.map((result, idx) => (
                <button
                  key={result.slug}
                  data-result-index={idx}
                  onClick={() => handleSearchSelect(result.slug)}
                  style={{
                    display: 'block',
                    width: '100%',
                    padding: '10px 16px',
                    background: idx === searchSelectedIdx ? 'rgba(255, 255, 255, 0.08)' : 'transparent',
                    border: 'none',
                    cursor: 'pointer',
                    textAlign: 'left',
                    transition: 'background 0.1s',
                  }}
                  // Keyboard scrolling can fire mouseenter under a stationary pointer.
                  onMouseMove={() => setSearchSelectedIdx(idx)}
                >
                  <div style={{ color: '#ffffff', fontSize: 14, fontWeight: 500, fontFamily, marginBottom: 4 }}>
                    {result.title}
                  </div>
                  <div style={{ color: 'rgba(255,255,255,0.4)', fontSize: 12, fontFamily, lineHeight: '18px', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                    {result.snippet}
                  </div>
                </button>
              ))}
            </div>
            {/* Footer hints */}
            {searchResults.length > 0 && (
              <div style={{
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'space-between',
                padding: '8px 16px',
                borderTop: '1px solid rgba(255,255,255,0.08)',
                fontSize: 12,
                color: 'rgba(255,255,255,0.35)',
                fontFamily,
              }}>
                <div style={{ display: 'flex', alignItems: 'center', gap: 16 }}>
                  <span style={{ display: 'flex', alignItems: 'center', gap: 4 }}>
                    <kbd style={{ background: 'rgba(255,255,255,0.85)', borderRadius: 3, padding: '0px 3px', fontSize: 9, color: '#000000' }}>↑</kbd>
                    <kbd style={{ background: 'rgba(255,255,255,0.85)', borderRadius: 3, padding: '0px 3px', fontSize: 9, color: '#000000' }}>↓</kbd>
                    {t('docs.search.hint.select')}
                  </span>
                  <span style={{ display: 'flex', alignItems: 'center', gap: 4 }}>
                    <kbd style={{ background: 'rgba(255,255,255,0.85)', borderRadius: 3, padding: '0px 3px', fontSize: 9, color: '#000000' }}>↵</kbd>
                    {t('docs.search.hint.open')}
                  </span>
                </div>
                <span style={{ display: 'flex', alignItems: 'center', gap: 4 }}>
                  <kbd style={{ background: 'rgba(255,255,255,0.85)', borderRadius: 3, padding: '0px 3px', fontSize: 9, color: '#000000' }}>esc</kbd>
                  {t('docs.search.hint.close')}
                </span>
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
};

export default DocsPage;
