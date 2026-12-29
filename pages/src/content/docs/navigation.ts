// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import type { TranslationKey } from '../../i18n/types';
import type { DocSlug } from './types';

export interface Page {
  slug: DocSlug;
  labelKey: TranslationKey;
}

interface Group {
  labelKey: TranslationKey;
  collapsible?: boolean;
  items: (Page & { children?: Page[] })[];
}

const quickstart: Page = { slug: 'quickstart', labelKey: 'docs.sidebar.quickstart' };

export const docGroups: readonly Group[] = [
  {
    labelKey: 'docs.sidebar.gettingStarted',
    items: [
      quickstart,
      { slug: 'installation', labelKey: 'docs.sidebar.installation' },
      { slug: 'configuration', labelKey: 'docs.sidebar.configuration', children: [
        { slug: 'chatgpt-preview', labelKey: 'docs.sidebar.chatgptPreview' },
      ] },
    ],
  },
  {
    labelKey: 'docs.sidebar.userGuide',
    items: [
      { slug: 'review', labelKey: 'docs.sidebar.review' },
      { slug: 'scan', labelKey: 'docs.sidebar.scan' },
      { slug: 'review-rules', labelKey: 'docs.sidebar.reviewRules' },
      { slug: 'reviewing-requirements', labelKey: 'docs.sidebar.reviewingRequirements' },
      { slug: 'viewer', labelKey: 'docs.sidebar.viewer' },
    ],
  },
  {
    labelKey: 'docs.sidebar.integrations',
    items: [
      { slug: 'coding-agents', labelKey: 'docs.sidebar.codingAgents', children: [
        { slug: 'agent-skill', labelKey: 'docs.sidebar.agentSkill' },
        { slug: 'claude-code', labelKey: 'docs.sidebar.claudeCode' },
        { slug: 'copilot-cli', labelKey: 'docs.sidebar.copilotCli' },
        { slug: 'delegate', labelKey: 'docs.sidebar.delegate' },
      ] },
      { slug: 'cicd', labelKey: 'docs.sidebar.cicd' },
      { slug: 'mcp', labelKey: 'docs.sidebar.mcp' },
      { slug: 'acp', labelKey: 'docs.sidebar.acp' },
    ],
  },
  {
    labelKey: 'docs.sidebar.reference', collapsible: true,
    items: [
      { slug: 'cli-reference', labelKey: 'docs.sidebar.cliReference' },
      { slug: 'advanced-configuration', labelKey: 'docs.sidebar.advancedConfiguration' },
      { slug: 'telemetry', labelKey: 'docs.sidebar.telemetry' },
      { slug: 'faq', labelKey: 'docs.sidebar.faq' },
    ],
  },
  {
    labelKey: 'docs.sidebar.contributors', collapsible: true,
    items: [
      { slug: 'contributing', labelKey: 'docs.sidebar.contributing' },
      { slug: 'architecture', labelKey: 'docs.sidebar.architecture' },
      { slug: 'tools', labelKey: 'docs.sidebar.tools' },
    ],
  },
];

function pagesIn(group: Group) {
  return group.items.flatMap(item => [item, ...(item.children ?? [])]);
}

export const docOrder: readonly DocSlug[] = docGroups.flatMap(pagesIn).map(page => page.slug);

// Quick start already covers setup; its next page is the first daily-use guide.
const readingPaths = docGroups.map(group => {
  const pages = pagesIn(group);
  switch (group.labelKey) {
    case 'docs.sidebar.gettingStarted': return pages.filter(page => page.slug !== quickstart.slug);
    case 'docs.sidebar.userGuide': return [quickstart, ...pages];
    default: return pages;
  }
});

export function adjacentDocs(slug: DocSlug) {
  const path = readingPaths.find(pages => pages.some(page => page.slug === slug)) ?? [];
  const index = path.findIndex(page => page.slug === slug);
  return { prevDoc: path[index - 1], nextDoc: path[index + 1] };
}

const known = new Set<string>(docOrder);
export function isDocSlug(value: string): value is DocSlug {
  return known.has(value);
}

// Published URLs are flat, even for Markdown files under integrations/.
export function docHref(href: string): string {
  const match = /^(?:(?:\.\.?\/)+|\/docs\/)(?:integrations\/)?([\w-]+)(?:\.md)?\/?([?#].*)?$/.exec(href);
  if (!match) return href;
  const slug = match[1] === 'ci' ? 'cicd' : match[1];
  return isDocSlug(slug) ? `/docs/${slug}${match[2] ?? ''}` : href;
}
