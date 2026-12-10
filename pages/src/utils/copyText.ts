// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

export async function copyText(text: string): Promise<boolean> {
  if (navigator.clipboard && window.isSecureContext) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {}
  }

  const previousFocus = document.activeElement;
  const selection = document.getSelection();
  const anchor = selection?.anchorNode;
  const focus = selection?.focusNode;
  const anchorOffset = selection?.anchorOffset ?? 0;
  const focusOffset = selection?.focusOffset ?? 0;
  const extraRanges = selection && selection.rangeCount > 1
    ? Array.from({ length: selection.rangeCount }, (_, index) => selection.getRangeAt(index).cloneRange())
    : [];
  const textarea = document.createElement('textarea');
  textarea.value = text;
  textarea.style.position = 'fixed';
  textarea.style.opacity = '0';
  document.body.appendChild(textarea);
  try {
    textarea.select();
    return document.execCommand('copy');
  } catch {
    return false;
  } finally {
    textarea.remove();
    if (previousFocus instanceof HTMLElement && document.activeElement !== previousFocus) {
      previousFocus.focus({ preventScroll: true });
    }
    if (selection && extraRanges.length > 0) {
      selection.removeAllRanges();
      for (const range of extraRanges) selection.addRange(range);
    } else if (selection && anchor && focus) {
      selection.setBaseAndExtent(anchor, anchorOffset, focus, focusOffset);
    }
  }
}
