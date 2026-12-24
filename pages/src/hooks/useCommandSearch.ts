// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import type { Dispatch, KeyboardEvent as ReactKeyboardEvent, SetStateAction } from 'react';

interface SearchResult<S extends string> {
  slug: S;
  title: string;
  snippet: string;
}

export function useCommandSearch<S extends string>(
  runSearch: (query: string, language: string) => SearchResult<S>[],
  language: string,
) {
  const [searchOpen, setSearchOpen] = useState(false);
  const [searchQuery, setSearchQuery] = useState('');
  const [searchSelectedIdx, setSearchSelectedIdx] = useState(0);
  const searchInputRef = useRef<HTMLInputElement>(null);

  const searchResults = useMemo(
    () => runSearch(searchQuery, language),
    [runSearch, searchQuery, language],
  );

  useEffect(() => {
    setSearchSelectedIdx(0);
  }, [searchResults]);

  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key === 'k') {
        const activeEl = document.activeElement;
        if (activeEl && (activeEl.tagName === 'INPUT' || activeEl.tagName === 'TEXTAREA') && !searchOpen) return;
        e.preventDefault();
        setSearchOpen(prev => !prev);
      }
      if (e.key === 'Escape') {
        setSearchOpen(false);
      }
    };
    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [searchOpen]);

  useEffect(() => {
    if (searchOpen) {
      setTimeout(() => searchInputRef.current?.focus(), 50);
    } else {
      setSearchQuery('');
    }
  }, [searchOpen]);

  return {
    searchOpen,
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
  setSearchSelectedIdx: Dispatch<SetStateAction<number>>,
  onSelect: (slug: S) => void,
) {
  return useCallback(
    (e: ReactKeyboardEvent) => {
      if (e.key === 'ArrowDown') {
        e.preventDefault();
        setSearchSelectedIdx(prev => Math.min(prev + 1, Math.max(0, searchResults.length - 1)));
      } else if (e.key === 'ArrowUp') {
        e.preventDefault();
        setSearchSelectedIdx(prev => Math.max(prev - 1, 0));
      } else if (e.key === 'Enter' && searchResults.length > 0) {
        const selected = searchResults[searchSelectedIdx];
        if (!selected) return;
        e.preventDefault();
        onSelect(selected.slug);
      }
    },
    [searchResults, searchSelectedIdx, setSearchSelectedIdx, onSelect],
  );
}
