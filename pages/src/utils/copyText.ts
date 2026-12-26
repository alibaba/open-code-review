// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

function captureControlSelection(activeElement: Element | null) {
  if (activeElement instanceof HTMLInputElement || activeElement instanceof HTMLTextAreaElement) {
    const { selectionStart, selectionEnd, selectionDirection } = activeElement;
    if (selectionStart !== null && selectionEnd !== null) {
      return () => activeElement.setSelectionRange(selectionStart, selectionEnd, selectionDirection ?? undefined);
    }
  }
}

function captureDocumentRanges(selection: Selection | null) {
  if (selection && selection.rangeCount > 1) {
    const ranges = Array.from({ length: selection.rangeCount }, (_, index) => selection.getRangeAt(index).cloneRange());
    return () => {
      selection.removeAllRanges();
      for (const range of ranges) selection.addRange(range);
    };
  }
  if (selection?.anchorNode && selection.focusNode) {
    const { anchorNode, anchorOffset, focusNode, focusOffset } = selection;
    return () => selection.setBaseAndExtent(anchorNode, anchorOffset, focusNode, focusOffset);
  }
}

function tryRestore(restore?: () => void) {
  try { restore?.(); } catch {}
}

export async function copyText(text: string, isCurrent = () => true): Promise<boolean> {
  if (navigator.clipboard && window.isSecureContext) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {
      if (!isCurrent()) return false;
    }
  }

  const previousFocus = document.activeElement;
  const selection = document.getSelection();
  const restoreDocumentRanges = captureDocumentRanges(selection);
  const restoreControlSelection = captureControlSelection(previousFocus);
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
      tryRestore(() => previousFocus.focus({ preventScroll: true }));
    }
    tryRestore(restoreDocumentRanges);
    tryRestore(restoreControlSelection);
    if (!restoreDocumentRanges) tryRestore(() => selection?.removeAllRanges());
  }
}
