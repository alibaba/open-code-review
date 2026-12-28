// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import type { Dispatch, KeyboardEvent as ReactKeyboardEvent, SetStateAction } from 'react';

interface SearchResult<S extends string> {
  slug: S;
  title: string;
  snippet: string;
}

export function useCommandSearch<Result extends SearchResult<string>>(
  runSearch: (query: string, language: string) => Result[],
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
      const lastIdx = Math.max(0, searchResults.length - 1);
      if (e.key === 'ArrowDown') {
        e.preventDefault();
        setSearchSelectedIdx(prev => Math.min(Math.max(prev, 0) + 1, lastIdx));
      } else if (e.key === 'ArrowUp') {
        e.preventDefault();
        setSearchSelectedIdx(prev => Math.min(Math.max(prev - 1, 0), lastIdx));
      } else if (e.key === 'Enter' && searchResults.length > 0) {
        e.preventDefault();
        const selected = searchResults[searchSelectedIdx];
        if (!selected) return;
        onSelect(selected.slug);
      }
    },
    [searchResults, searchSelectedIdx, setSearchSelectedIdx, onSelect],
  );
}
