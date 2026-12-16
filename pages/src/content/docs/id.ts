// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

/* The Indonesian docs bundle loads on demand via loadLanguageContent in index.ts.
 * Keep availableTranslations.id in sync with these keys so pages and search
 * fall back to English for the remaining articles. id.test.ts checks both lists. */

import type { LocalizedDocs } from './types';

import idQuickstart from './id/quickstart.md';
import idInstallation from './id/installation.md';
import idConfiguration from './id/configuration.md';
import idChatGPTPreview from './id/chatgpt-preview.md';
import idCliReference from './id/cli-reference.md';
import idContributing from './id/contributing.md';

const idDocs: LocalizedDocs = {
  'quickstart': idQuickstart,
  'installation': idInstallation,
  'configuration': idConfiguration,
  'chatgpt-preview': idChatGPTPreview,
  'cli-reference': idCliReference,
  'contributing': idContributing,
};

export default idDocs;
