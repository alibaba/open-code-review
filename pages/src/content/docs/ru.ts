// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

/* Russian docs content bundle — loaded on demand via loadLanguageContent in
 * index.ts. Russian currently translates every slug; if a translation is
 * removed, also drop its slug from availableTranslations.ru in index.ts so
 * pages and search fall back to English. A test keeps the directory in sync
 * with these keys. */

import type { LocalizedDocs } from './types';

import ruQuickstart from './ru/quickstart.md';
import ruReview from './ru/review.md';
import ruScan from './ru/scan.md';
import ruAdvancedConfiguration from './ru/advanced-configuration.md';
import ruInstallation from './ru/installation.md';
import ruConfiguration from './ru/configuration.md';
import ruChatGPTPreview from './ru/chatgpt-preview.md';
import ruCliReference from './ru/cli-reference.md';
import ruReviewRules from './ru/review-rules.md';
import ruReviewingRequirements from './ru/reviewing-requirements.md';
import ruArchitecture from './ru/architecture.md';
import ruTools from './ru/tools.md';
import ruMcp from './ru/mcp.md';
import ruViewer from './ru/viewer.md';
import ruTelemetry from './ru/telemetry.md';
import ruCodingAgents from './ru/integrations/coding-agents.md';
import ruAgentSkill from './ru/integrations/agent-skill.md';
import ruClaudeCode from './ru/integrations/claude-code.md';
import ruCicd from './ru/integrations/ci.md';
import ruDelegate from './ru/integrations/delegate.md';
import ruAcp from './ru/integrations/acp.md';
import ruCopilotCli from './ru/integrations/copilot-cli.md';
import ruContributing from './ru/contributing.md';
import ruFaq from './ru/faq.md';

const ruDocs: LocalizedDocs = {
  'quickstart': ruQuickstart,
  'review': ruReview,
  'scan': ruScan,
  'advanced-configuration': ruAdvancedConfiguration,
  'installation': ruInstallation,
  'configuration': ruConfiguration,
  'chatgpt-preview': ruChatGPTPreview,
  'cli-reference': ruCliReference,
  'review-rules': ruReviewRules,
  'reviewing-requirements': ruReviewingRequirements,
  'architecture': ruArchitecture,
  'tools': ruTools,
  'mcp': ruMcp,
  'viewer': ruViewer,
  'telemetry': ruTelemetry,
  'coding-agents': ruCodingAgents,
  'agent-skill': ruAgentSkill,
  'claude-code': ruClaudeCode,
  'cicd': ruCicd,
  'delegate': ruDelegate,
  'acp': ruAcp,
  'copilot-cli': ruCopilotCli,
  'contributing': ruContributing,
  'faq': ruFaq,
};

export default ruDocs;
