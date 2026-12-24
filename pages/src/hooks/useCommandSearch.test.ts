// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { act, renderHook } from '@testing-library/react';
import { useState, type KeyboardEvent as ReactKeyboardEvent } from 'react';
import { describe, expect, it, vi } from 'vitest';
import { useSearchKeyboardNav } from './useCommandSearch';

function keyEvent(key: string) {
  return {
    key,
    preventDefault: vi.fn(),
  } as unknown as ReactKeyboardEvent;
}

describe('useSearchKeyboardNav', () => {
  it('keeps selected index non-negative when pressing ArrowDown on empty results', () => {
    const onSelect = vi.fn();
    const { result } = renderHook(() => {
      const [idx, setIdx] = useState(0);
      const onKeyDown = useSearchKeyboardNav([], idx, setIdx, onSelect);
      return { idx, onKeyDown };
    });

    act(() => {
      result.current.onKeyDown(keyEvent('ArrowDown'));
    });

    expect(result.current.idx).toBe(0);

    act(() => {
      result.current.onKeyDown(keyEvent('Enter'));
    });

    expect(onSelect).not.toHaveBeenCalled();
  });

  it('clamps ArrowDown/ArrowUp within non-empty results and selects active slug on Enter', () => {
    const results = [
      { slug: 'quickstart', title: 'Quickstart', snippet: '...' },
      { slug: 'cli', title: 'CLI', snippet: '...' },
    ];
    const onSelect = vi.fn();
    const { result } = renderHook(() => {
      const [idx, setIdx] = useState(0);
      const onKeyDown = useSearchKeyboardNav(results, idx, setIdx, onSelect);
      return { idx, onKeyDown };
    });

    act(() => {
      result.current.onKeyDown(keyEvent('ArrowDown'));
    });
    expect(result.current.idx).toBe(1);

    act(() => {
      result.current.onKeyDown(keyEvent('ArrowDown'));
    });
    expect(result.current.idx).toBe(1);

    act(() => {
      result.current.onKeyDown(keyEvent('Enter'));
    });
    expect(onSelect).toHaveBeenCalledWith('cli');

    act(() => {
      result.current.onKeyDown(keyEvent('ArrowUp'));
      result.current.onKeyDown(keyEvent('ArrowUp'));
    });
    expect(result.current.idx).toBe(0);
  });

  it('clamps stale out-of-range index on ArrowUp/ArrowDown and prevents default on Enter', () => {
    const results = [
      { slug: 'quickstart', title: 'Quickstart', snippet: '...' },
      { slug: 'cli', title: 'CLI', snippet: '...' },
    ];
    const onSelect = vi.fn();
    const { result } = renderHook(() => {
      const [idx, setIdx] = useState(4);
      const onKeyDown = useSearchKeyboardNav(results, idx, setIdx, onSelect);
      return { idx, onKeyDown };
    });

    const enterEvent = keyEvent('Enter');
    act(() => {
      result.current.onKeyDown(enterEvent);
    });
    expect(enterEvent.preventDefault).toHaveBeenCalledTimes(1);
    expect(onSelect).not.toHaveBeenCalled();

    act(() => {
      result.current.onKeyDown(keyEvent('ArrowUp'));
    });
    expect(result.current.idx).toBe(1);

    act(() => {
      result.current.onKeyDown(keyEvent('ArrowDown'));
    });
    expect(result.current.idx).toBe(1);
  });
});
