// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { LanguageProvider } from '../i18n';
import Navbar from './Navbar';

describe('navbar documentation links', () => {
  afterEach(() => vi.unstubAllGlobals());

  it.each([1280, 375])('shows a single Docs tab and keeps Get Started linked to quick start at %ipx', async width => {
    vi.stubGlobal('innerWidth', width);
    const user = userEvent.setup();
    render(<MemoryRouter><LanguageProvider><Navbar /></LanguageProvider></MemoryRouter>);

    const home = screen.getByRole('link', { name: 'Open Code Review' });
    expect(home).toHaveAttribute('href', '/');
    await user.tab();
    expect(home).toHaveFocus();
    expect(screen.getByRole('link', { name: 'Get Started' })).toHaveAttribute('href', '/docs/quickstart');
    if (width === 375) await user.click(screen.getByLabelText('Menu'));
    const docs = screen.getByRole('link', { name: 'Docs' });
    expect(docs).toHaveTextContent('Docs');
    expect(docs).toHaveAttribute('href', '/docs');
    expect(screen.queryByRole('link', { name: 'Quick Start' })).not.toBeInTheDocument();
  });
});
