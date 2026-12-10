// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { afterEach, describe, expect, it, vi } from 'vitest';
import { copyText } from './copyText';

describe('copyText clipboard fallback', () => {
  afterEach(() => vi.unstubAllGlobals());

  it.each(['succeeds', 'returns false', 'throws'])('cleans up the selection when execCommand %s', async outcome => {
    const text = 'npm run build';
    const fallbackDocument = document.implementation.createHTMLDocument();
    const writeText = vi.fn().mockRejectedValue(new Error('Permission denied'));
    let selection: string | undefined;
    const execCommand = vi.fn(() => {
      const field = fallbackDocument.querySelector('textarea');
      selection = field?.value.slice(field.selectionStart, field.selectionEnd);
      if (outcome === 'throws') throw new Error('Copy unavailable');
      return outcome === 'succeeds';
    });
    vi.stubGlobal('document', Object.assign(fallbackDocument, { execCommand }));
    vi.stubGlobal('navigator', { clipboard: { writeText } });
    vi.stubGlobal('isSecureContext', true);

    expect(await copyText(text)).toBe(outcome === 'succeeds');
    expect(writeText).toHaveBeenCalledWith(text);
    expect(execCommand).toHaveBeenCalledWith('copy');
    expect(selection).toBe(text);
    expect(fallbackDocument.querySelector('textarea')).toBeNull();
  });
});
