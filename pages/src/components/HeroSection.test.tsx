// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { describe, it, expect, vi } from 'vitest';
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { LanguageProvider } from '../i18n';
import HeroSection from './HeroSection';

const shader = vi.hoisted(() => vi.fn(() => null));
vi.mock('./ColorBends', () => ({ default: shader }));

function renderHero() {
  return render(
    <MemoryRouter>
      <LanguageProvider>
        <HeroSection />
      </LanguageProvider>
    </MemoryRouter>,
  );
}

// The panel is found through the id that `aria-controls` already points at, so
// the test leans on the accessibility wiring instead of a test-only hook.
const panel = () => document.getElementById('install-more-panel');
const trigger = () => screen.getByRole('button', { name: /More|Windows/i });

describe('HeroSection install channels', () => {
  it('keeps the fallback and installation controls when WebGL is unavailable', async () => {
    const failure = new Error('WebGL unavailable');
    const log = vi.spyOn(console, 'error').mockImplementation(() => {});
    const onError = (event: ErrorEvent) => {
      if (event.error === failure) event.preventDefault();
    };
    window.addEventListener('error', onError);
    shader.mockImplementation(() => { throw failure; });
    try {
      const { container } = renderHero();
      await waitFor(() => expect(log).toHaveBeenCalledWith(
        'ErrorBoundary caught an error:', failure, expect.anything(),
      ));
      expect(container.querySelector('[style*="radial-gradient"]')).toBeInTheDocument();
      await userEvent.setup().click(screen.getByRole('button', { name: 'Homebrew' }));
      expect(screen.getByText('brew install open-code-review')).toBeVisible();
    } finally {
      shader.mockReset();
      window.removeEventListener('error', onError);
      log.mockRestore();
    }
  });

  it('starts on the first channel with the panel closed', () => {
    renderHero();
    expect(screen.getByText('npm i -g @alibaba-group/open-code-review')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'CLI' })).toHaveAttribute('href', '/docs/quickstart?mode=cli');
    expect(panel()).toBeNull();
  });

  it('shows and copies the agent command independently of the selected CLI channel', async () => {
    const user = userEvent.setup();
    const command = 'npx skills add alibaba/open-code-review';
    vi.stubGlobal('isSecureContext', true);
    try {
      renderHero();
      await user.click(screen.getByRole('button', { name: 'Homebrew' }));

      const agent = within(screen.getByRole('region', { name: 'Add to your agent' }));
      expect(agent.getByRole('link', { name: 'Add to your agent' })).toHaveAttribute('href', '/docs/quickstart?mode=agent');
      expect(agent.getByText(command)).toBeVisible();
      await user.click(agent.getByRole('button', { name: `Copy: ${command}` }));
      expect(await navigator.clipboard.readText()).toBe(command);
      expect(screen.getByRole('status')).toHaveTextContent('Copied!');
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it.each(['Copied!', 'Copy failed'])('keeps the second copy result (%s) for its full duration', async expected => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    vi.stubGlobal('isSecureContext', true);
    try {
      userEvent.setup();
      renderHero();
      const status = screen.getByRole('status');
      expect(status).toBeEmptyDOMElement();

      await act(async () => { fireEvent.click(screen.getByRole('button', { name: /^Copy: npm / })); });
      const firstMessage = within(status).getByText('Copied!');
      act(() => { vi.advanceTimersByTime(1199); });

      if (expected === 'Copy failed') {
        vi.spyOn(navigator.clipboard, 'writeText').mockRejectedValueOnce(new Error('Permission denied'));
      }
      await act(async () => {
        fireEvent.click(screen.getByRole('button', { name: /^Copy: npx / }));
        await vi.advanceTimersByTimeAsync(1);
      });
      expect(firstMessage).not.toBeInTheDocument();
      act(() => { vi.advanceTimersByTime(1199); });
      expect(within(status).getByText(expected)).toBeVisible();
      act(() => { vi.advanceTimersByTime(1); });
      expect(status).toBeEmptyDOMElement();
      expect(screen.getByRole('status')).toBe(status);
    } finally {
      vi.restoreAllMocks();
      vi.unstubAllGlobals();
      vi.useRealTimers();
    }
  });

  it.each(['Copied!', 'Copy failed'])('keeps the latest click result (%s) when the first copy finishes last', async expected => {
    const user = userEvent.setup();
    vi.stubGlobal('isSecureContext', true);
    try {
      let finishFirst!: () => void;
      const write = vi.spyOn(navigator.clipboard, 'writeText').mockImplementationOnce(() =>
        new Promise<void>((resolve, reject) => {
          finishFirst = expected === 'Copied!' ? () => reject(new Error('Late failure')) : resolve;
        }),
      );
      if (expected === 'Copied!') write.mockResolvedValueOnce(undefined);
      else write.mockRejectedValueOnce(new Error('Permission denied'));

      renderHero();
      await user.click(screen.getByRole('button', { name: /^Copy: npm / }));
      await user.click(screen.getByRole('button', { name: /^Copy: npx / }));
      const latestNotice = within(screen.getByRole('status')).getByText(expected);
      const createElement = vi.spyOn(document, 'createElement');
      await act(async () => finishFirst());
      expect(latestNotice).toBeVisible();
      expect(createElement).not.toHaveBeenCalledWith('textarea');
    } finally {
      vi.restoreAllMocks();
      vi.unstubAllGlobals();
    }
  });

  it('does not start a legacy copy after leaving the page', async () => {
    const user = userEvent.setup();
    vi.stubGlobal('isSecureContext', true);
    try {
      let deny!: () => void;
      vi.spyOn(navigator.clipboard, 'writeText').mockImplementationOnce(() => new Promise<void>((_, reject) => {
        deny = () => reject(new Error('Late denial'));
      }));
      const hero = renderHero();
      await user.click(screen.getByRole('button', { name: /^Copy: npm / }));
      hero.unmount();
      const createElement = vi.spyOn(document, 'createElement');
      await act(async () => deny());
      expect(createElement).not.toHaveBeenCalledWith('textarea');
    } finally {
      vi.restoreAllMocks();
      vi.unstubAllGlobals();
    }
  });

  it('picking an overflow channel swaps the command and closes the panel', async () => {
    const user = userEvent.setup();
    renderHero();

    await user.click(trigger());
    expect(panel()).not.toBeNull();

    await user.click(screen.getByRole('button', { name: /Windows/i }));

    expect(screen.getByText('irm https://open-codereview.ai/install.ps1 | iex')).toBeTruthy();
    expect(panel()).toBeNull();
  });

  it('closes when a primary tab is clicked', async () => {
    const user = userEvent.setup();
    renderHero();

    await user.click(trigger());
    await user.click(screen.getByRole('button', { name: /Homebrew/i }));

    expect(screen.getByText('brew install open-code-review')).toBeTruthy();
    expect(panel()).toBeNull();
  });

  // Keyboard activation dispatches `click` with no preceding `mousedown`, so
  // this does not go through the same path as the test above.
  it('closes when a primary tab is activated by keyboard', async () => {
    const user = userEvent.setup();
    renderHero();

    await user.click(trigger());
    screen.getByRole('button', { name: /Homebrew/i }).focus();
    await user.keyboard('{Enter}');

    expect(screen.getByText('brew install open-code-review')).toBeTruthy();
    expect(panel()).toBeNull();
  });

  it('closes on Escape and on an outside click', async () => {
    const user = userEvent.setup();
    renderHero();

    await user.click(trigger());
    await user.keyboard('{Escape}');
    expect(panel()).toBeNull();

    await user.click(trigger());
    await user.click(document.body);
    expect(panel()).toBeNull();
  });

  it('reflects the selected overflow channel on the trigger', async () => {
    const user = userEvent.setup();
    renderHero();
    expect(screen.getByRole('button', { name: /^More$/i })).toBeTruthy();

    await user.click(trigger());
    await user.click(screen.getByRole('button', { name: /Windows/i }));

    const collapsed = screen.getByRole('button', { name: /Windows/i });
    expect(collapsed.getAttribute('aria-expanded')).toBe('false');
    expect(screen.queryByRole('button', { name: /^More$/i })).toBeNull();
  });
});
