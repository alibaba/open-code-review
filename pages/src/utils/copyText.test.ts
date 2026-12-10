// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { afterEach, describe, expect, it, vi } from 'vitest';
import { copyText } from './copyText';

function mockLegacyCopy(execCommand: () => boolean) {
  vi.stubGlobal('isSecureContext', false);
  Object.defineProperty(document, 'execCommand', { configurable: true, value: execCommand });
}

describe('copyText clipboard fallback', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    Reflect.deleteProperty(document, 'execCommand');
    document.getSelection()?.removeAllRanges();
    document.body.replaceChildren();
  });

  it.each(['input', 'textarea'] as const)('restores a backward selection inside a focused %s', async tag => {
    const field = document.createElement(tag);
    field.value = 'before during after';
    document.body.appendChild(field);
    field.focus();
    const selection = document.getSelection()!;
    selection.removeAllRanges();
    field.setSelectionRange(7, 13, 'backward');
    expect(selection.rangeCount).toBe(0);
    mockLegacyCopy(() => {
      (document.body.lastElementChild as HTMLTextAreaElement).focus();
      field.setSelectionRange(0, 0);
      selection.collapse(document.body, 0);
      return true;
    });
    expect(await copyText('ocr review')).toBe(true);
    expect(document.activeElement).toBe(field);
    expect([field.selectionStart, field.selectionEnd, field.selectionDirection]).toEqual([7, 13, 'backward']);
    expect(selection.rangeCount).toBe(0);
  });

  it('leaves an initially empty document selection empty', async () => {
    const selection = document.getSelection()!;
    selection.removeAllRanges();
    mockLegacyCopy(() => {
      selection.collapse(document.body, 0);
      return false;
    });
    expect(await copyText('ocr review')).toBe(false);
    expect(selection.rangeCount).toBe(0);
  });

  it('keeps the copy result if the selected text changes during focus restoration', async () => {
    const button = document.createElement('button');
    const text = document.createTextNode('selected text');
    document.body.append(button, text);
    const selection = document.getSelection()!;
    button.focus();
    selection.setBaseAndExtent(text, 8, text, 1);
    button.addEventListener('focus', () => { text.data = ''; }, { once: true });
    mockLegacyCopy(() => {
      document.querySelector('textarea')!.focus();
      return true;
    });
    expect(await copyText('ocr review')).toBe(true);
    expect(text.data).toBe('');
  });

  it.each(['succeeds', 'throws'])('restores the original text range when restoring focus %s', async outcome => {
    const button = document.createElement('button');
    const paragraph = document.createElement('p');
    paragraph.textContent = 'before during after';
    document.body.append(button, paragraph);
    const selection = document.getSelection()!;
    button.focus();
    selection.setBaseAndExtent(paragraph.firstChild!, 13, paragraph.firstChild!, 7);
    mockLegacyCopy(() => {
      document.querySelector('textarea')!.focus();
      selection.removeAllRanges();
      if (outcome === 'throws') vi.spyOn(button, 'focus').mockImplementationOnce(() => { throw new Error('Cannot focus'); });
      return true;
    });
    expect(await copyText('ocr review')).toBe(true);
    if (outcome === 'succeeds') expect(document.activeElement).toBe(button);
    expect(selection.toString()).toBe('during');
    expect(selection.anchorNode).toBe(paragraph.firstChild);
    expect(selection.anchorOffset).toBe(13);
    expect(selection.focusOffset).toBe(7);
  });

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
