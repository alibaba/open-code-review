// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import type { KeyboardEvent as ReactKeyboardEvent, RefObject } from 'react';

interface SearchResult<S extends string> {
  slug: S;
  title: string;
  snippet: string;
}

export function useCommandSearch<Result extends SearchResult<string>>(
  runSearch: (query: string, language: string) => Result[],
  language: string,
  fallbackFocus: RefObject<HTMLElement>,
  enabled = true,
) {
  const [searchOpen, setSearchOpen] = useState(false);
  const [searchQuery, setSearchQuery] = useState('');
  const [searchSelectedIdx, setSearchSelectedIdx] = useState(0);
  const searchInputRef = useRef<HTMLInputElement>(null);
  const opener = useRef<HTMLElement | null>(null);

  const openSearch = useCallback((trigger: HTMLElement | null) => {
    opener.current = trigger;
    setSearchOpen(true);
  }, []);

  const dismissSearch = useCallback(() => {
    setSearchOpen(false);
    const origin = opener.current;
    // A layout change can remove the trigger or hide it inside a collapsed menu.
    if (origin?.isConnected && origin !== document.body) {
      origin.focus();
      if (document.activeElement === origin) return;
    }
    fallbackFocus.current?.focus({ preventScroll: !origin || origin === document.body });
  }, [fallbackFocus]);

  const searchResults = useMemo(
    () => runSearch(searchQuery, language),
    [runSearch, searchQuery, language],
  );

  useEffect(() => {
    setSearchSelectedIdx(0);
  }, [searchResults]);

  useEffect(() => {
    if (!enabled) {
      setSearchOpen(false);
      return;
    }
    const handleKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key === 'k') {
        const activeEl = document.activeElement;
        if (activeEl && (activeEl.tagName === 'INPUT' || activeEl.tagName === 'TEXTAREA') && !searchOpen) return;
        e.preventDefault();
        if (!searchOpen) {
          openSearch(activeEl instanceof HTMLElement ? activeEl : null);
          return;
        }
      } else if (e.key !== 'Escape' || !searchOpen) {
        return;
      }
      dismissSearch();
    };
    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [enabled, searchOpen, openSearch, dismissSearch]);

  useEffect(() => {
    if (searchOpen) {
      searchInputRef.current?.focus();
    } else {
      opener.current = null;
      setSearchQuery('');
    }
  }, [searchOpen]);

  return {
    searchOpen,
    openSearch,
    dismissSearch,
    setSearchOpen,
    searchQuery,
    setSearchQuery,
    searchSelectedIdx,
    setSearchSelectedIdx,
    searchInputRef,
    searchResults,
  };
}

export function useSearchKeyboardNav<S extends string>(
  searchResults: readonly SearchResult<S>[],
  searchSelectedIdx: number,
  onMove: (index: number) => void,
  onSelect: (slug: S) => void,
) {
  return useCallback(
    (e: ReactKeyboardEvent) => {
      const lastIdx = Math.max(0, searchResults.length - 1);
      if (e.key === 'ArrowDown') {
        e.preventDefault();
        onMove(Math.min(Math.max(searchSelectedIdx, 0) + 1, lastIdx));
      } else if (e.key === 'ArrowUp') {
        e.preventDefault();
        onMove(Math.min(Math.max(searchSelectedIdx - 1, 0), lastIdx));
      } else if (e.key === 'Enter' && searchResults.length > 0) {
        e.preventDefault();
        const selected = searchResults[searchSelectedIdx];
        if (!selected) return;
        onSelect(selected.slug);
      }
    },
    [searchResults, searchSelectedIdx, onMove, onSelect],
  );
}
