// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import type { Language } from '../../i18n/types';
import type { DocSlug } from './types';
import legacyAnchors from '../../i18n/legacyDocAnchors.json';

// Some old fragments (especially "-2") identified different sections by locale.
type LegacyTarget = string | Partial<Record<Language, string>>;
const aliases: Partial<Record<DocSlug, Record<string, LegacyTarget>>> = legacyAnchors;

export function resolveDocAnchor(slug: DocSlug, language: Language, id: string): string {
  const target = aliases[slug]?.[id];
  return typeof target === 'string' ? target : target?.[language] ?? id;
}
