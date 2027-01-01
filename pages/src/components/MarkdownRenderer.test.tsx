// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { LanguageProvider } from '../i18n';
import { getDocContent, loadLanguageContent } from '../content/docs';
import { docHref } from '../content/docs/navigation';
import { extractHeadings } from '../utils/extractHeadings';
import MarkdownRenderer from './MarkdownRenderer';

// The headings are Russian on purpose: explicit heading IDs exist for text that
// cannot produce a usable ASCII slug on its own. Held in constants rather than
// inline, because a marker comment on the JSX line would render as heading text.
const H2 = 'Что делает навык'; // allow-non-english: fixture heading that cannot produce an ASCII slug
const H4 = 'Публикация'; // allow-non-english: fixture heading that cannot produce an ASCII slug
const CONTENT = `## ${H2} {#what-the-skill-does}\n\n#### ${H4} {#service-account}`;

it('renders formatted link labels with flat, shareable docs URLs', () => {
  const content = '[Use **CI**](../integrations/ci/#github-actions) · [CLI](../quickstart/?mode=cli)';
  render(<LanguageProvider><MarkdownRenderer content={content} resolveLink={docHref} /></LanguageProvider>);
  expect(screen.getByRole('link', { name: 'Use CI' })).toHaveAttribute('href', '/docs/cicd#github-actions');
  expect(screen.getByRole('link', { name: 'CLI' })).toHaveAttribute('href', '/docs/quickstart?mode=cli');
});

it('links tool names in the overview and TOC to visible headings outside folded examples', async () => {
  const content = getDocContent('tools', { language: 'en', docs: await loadLanguageContent('en') });
  const { container } = render(<LanguageProvider><MarkdownRenderer content={content} /></LanguageProvider>);
  const toc = extractHeadings(content);
  const examples = container.querySelectorAll('details code.language-json');
  expect(examples).toHaveLength(6);
  for (const example of examples) {
    const { name } = JSON.parse(example.textContent!);
    const heading = screen.getByRole('heading', { name, level: 2 });
    expect(heading.closest('details')).toBeNull();
    expect(toc).toContainEqual({ text: name, id: heading.id, level: 2 });
    expect(screen.getByRole('link', { name })).toHaveAttribute('href', `#${heading.id}`);
    expect(example.closest('details')).not.toHaveAttribute('open');
  }
});

describe('MarkdownRenderer code copying', () => {
  it('announces successive keyboard copies and a failure in the same live region', async () => {
    const user = userEvent.setup();
    vi.stubGlobal('isSecureContext', true);
    try {
      render(<LanguageProvider><MarkdownRenderer content={'```\nocr review\n```'} /></LanguageProvider>);
      const status = screen.getByRole('status');
      expect(status).toBeEmptyDOMElement();
      await user.tab();
      expect(screen.getByRole('button', { name: 'Copy' })).toHaveFocus();
      await user.keyboard('{Enter}');
      expect(await navigator.clipboard.readText()).toBe('ocr review');
      const firstNotice = within(status).getByText('Copied!');
      await user.keyboard('{Enter}');
      expect(firstNotice).not.toBeInTheDocument();
      expect(status).toHaveTextContent('Copied!');
      vi.spyOn(navigator.clipboard, 'writeText').mockRejectedValueOnce(new Error('Permission denied'));
      await user.keyboard('{Enter}');
      expect(status).toHaveTextContent('Copy failed');
      expect(screen.getByRole('status')).toBe(status);
    } finally {
      vi.restoreAllMocks();
      vi.unstubAllGlobals();
    }
  });
});

describe('MarkdownRenderer heading IDs', () => {
  it('renders an explicit heading ID without displaying its marker', () => {
    render(
      <LanguageProvider>
        <MarkdownRenderer content={CONTENT} />
      </LanguageProvider>,
    );

    const heading = screen.getByRole('heading', { name: H2 });
    expect(heading.getAttribute('id')).toBe('what-the-skill-does');
    expect(heading.textContent).not.toContain('{#what-the-skill-does}');
    expect(screen.getByRole('heading', { name: H4, level: 4 }).getAttribute('id')).toBe('service-account');
  });

  it('renders inline commands without literal backticks or anchor markers', () => {
    render(
      <LanguageProvider>
        <MarkdownRenderer content={'## `ocr review` options {#review-options}'} />
      </LanguageProvider>,
    );
    const heading = screen.getByRole('heading', { name: 'ocr review options' });
    expect(heading.id).toBe('review-options');
    expect(heading.querySelector('code')).toHaveTextContent('ocr review');
  });

  it('renders unique IDs for repeated headings', () => {
    render(
      <LanguageProvider>
        <MarkdownRenderer content={'## Schema\n\n## Schema\n\n### Output\n\n### Output'} />
      </LanguageProvider>,
    );

    expect(screen.getAllByRole('heading', { name: 'Schema' }).map((heading) => heading.id)).toEqual([
      'schema',
      'schema-2',
    ]);
    expect(screen.getAllByRole('heading', { name: 'Output' }).map((heading) => heading.id)).toEqual([
      'output',
      'output-2',
    ]);
  });

  it('keeps rendered heading IDs aligned with the TOC extraction', () => {
    const content = [
      'Setext title',
      '=============',
      '',
      '## Schema',
      '',
      '~~~',
      '## Fake heading inside a code block',
      '~~~',
      '',
      '## Schema',
      '### Output',
      '### Output',
    ].join('\n');
    const { container } = render(
      <LanguageProvider>
        <MarkdownRenderer content={content} />
      </LanguageProvider>,
    );

    const renderedTocHeadingIds = Array.from(container.querySelectorAll('h2, h3')).map((heading) => heading.id);
    expect(renderedTocHeadingIds).toEqual(extractHeadings(content).map(({ id }) => id));
  });

  it.each([
    ['ja', 'agent-skill'],
    ['ja', 'chatgpt-preview'],
    ['ja', 'claude-code'],
    ['ja', 'copilot-cli'],
    ['ja', 'delegate'],
    ['ja', 'installation'],
    ['ja', 'mcp'],
    ['ja', 'viewer'],
    ['ko', 'chatgpt-preview'],
    ['ko', 'reviewing-requirements'],
    ['ru', 'agent-skill'],
    ['ru', 'chatgpt-preview'],
    ['ru', 'claude-code'],
    ['ru', 'configuration'],
    ['ru', 'copilot-cli'],
    ['ru', 'delegate'],
    ['ru', 'installation'],
    ['ru', 'mcp'],
    ['ru', 'review-rules'],
    ['ru', 'reviewing-requirements'],
    ['ru', 'viewer'],
  ] as const)('restores every TOC target in the %s %s docs', async (language, slug) => {
    const docs = await loadLanguageContent(language);
    const content = getDocContent(slug, { language, docs });
    const toc = extractHeadings(content);
    const { container } = render(
      <LanguageProvider>
        <MarkdownRenderer content={content} />
      </LanguageProvider>,
    );
    const renderedHeadingIds = Array.from(container.querySelectorAll('h2, h3'), heading => heading.id);

    expect(toc.length).toBeGreaterThan(0);
    expect(toc.every(({ id }) => id.length > 0)).toBe(true);
    expect(new Set(toc.map(({ id }) => id)).size).toBe(toc.length);
    expect(renderedHeadingIds).toEqual(toc.map(({ id }) => id));
  });
});
