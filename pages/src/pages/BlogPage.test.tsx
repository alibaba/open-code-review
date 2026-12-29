// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { fireEvent, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, expect, it, vi } from 'vitest';
import { LanguageProvider } from '../i18n';
import BlogPage from './BlogPage';

function renderBlog(path = '/blog') {
  vi.stubGlobal('innerWidth', 1024);
  render(
    <MemoryRouter initialEntries={[path]}>
      <LanguageProvider>
        <Routes><Route path="/blog/:slug?" element={<BlogPage />} /></Routes>
      </LanguageProvider>
    </MemoryRouter>,
  );
}

afterEach(() => vi.unstubAllGlobals());

it('does not intercept the search shortcut or restore stale focus on a blog post', async () => {
  vi.stubGlobal('IntersectionObserver', class { observe() {} disconnect() {} });
  const user = userEvent.setup();
  renderBlog('/blog/introducing-ocr-blog');
  const back = screen.getByRole('button', { name: /Back to Blog/ });
  back.focus();
  const unhandled = fireEvent.keyDown(back, { key: 'k', ctrlKey: true });
  await user.tab();
  const next = document.activeElement;
  expect(next).not.toBe(back);
  await user.keyboard('{Escape}');
  expect(next).toHaveFocus();
  expect(unhandled).toBe(true);
});

it('keeps the reading position when dismissing a shortcut search opened from the page body', async () => {
  const user = userEvent.setup();
  renderBlog();
  const title = screen.getByRole('heading', { level: 1 });
  const focus = vi.spyOn(title, 'focus');
  await user.keyboard('{Control>}k{/Control}');
  expect(screen.getByRole('textbox')).toHaveFocus();
  await user.keyboard('{Escape}');
  expect(focus).toHaveBeenCalledWith({ preventScroll: true });
});

it('returns focus to the blog search opener on backdrop click or Escape', async () => {
  const user = userEvent.setup();
  renderBlog();
  const trigger = screen.getByRole('button', { name: /Search posts/ });
  await user.click(trigger);
  await user.click(screen.getByRole('dialog'));
  expect(trigger).toHaveFocus();

  const filter = screen.getByRole('button', { name: 'All' });
  filter.focus();
  await user.keyboard('{Control>}k{/Control}');
  expect(screen.getByRole('textbox')).toHaveFocus();
  await user.keyboard('{Escape}');
  expect(filter).toHaveFocus();
});

it('falls back to the blog heading when resizing removes the opener', async () => {
  const user = userEvent.setup();
  renderBlog();
  const trigger = screen.getByRole('button', { name: /Search posts/ });
  await user.click(trigger);
  vi.stubGlobal('innerWidth', 390);
  fireEvent.resize(window);
  expect(trigger).not.toBeInTheDocument();
  await user.keyboard('{Escape}');
  expect(screen.getByRole('heading', { level: 1 })).toHaveFocus();
});
