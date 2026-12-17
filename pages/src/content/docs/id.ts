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
import idReviewRules from './id/review-rules.md';
import idReviewingRequirements from './id/reviewing-requirements.md';
import idArchitecture from './id/architecture.md';
import idTools from './id/tools.md';
import idViewer from './id/viewer.md';
import idTelemetry from './id/telemetry.md';
import idContributing from './id/contributing.md';

const idDocs: LocalizedDocs = {
  'quickstart': idQuickstart,
  'installation': idInstallation,
  'configuration': idConfiguration,
  'chatgpt-preview': idChatGPTPreview,
  'cli-reference': idCliReference,
  'review-rules': idReviewRules,
  'reviewing-requirements': idReviewingRequirements,
  'architecture': idArchitecture,
  'tools': idTools,
  'viewer': idViewer,
  'telemetry': idTelemetry,
  'contributing': idContributing,
};

export default idDocs;
