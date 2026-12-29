// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

/* Indonesian docs content bundle — loaded on demand via loadLanguageContent in
 * index.ts. CompleteLocalizedDocs requires every slug. i18n/id.test.ts and
 * content/docs/directory.test.ts check that the availability registry agrees. */

import type { CompleteLocalizedDocs } from './types';

import idQuickstart from './id/quickstart.md';
import idReview from './id/review.md';
import idScan from './id/scan.md';
import idAdvancedConfiguration from './id/advanced-configuration.md';
import idInstallation from './id/installation.md';
import idConfiguration from './id/configuration.md';
import idChatGPTPreview from './id/chatgpt-preview.md';
import idCliReference from './id/cli-reference.md';
import idReviewRules from './id/review-rules.md';
import idReviewingRequirements from './id/reviewing-requirements.md';
import idArchitecture from './id/architecture.md';
import idTools from './id/tools.md';
import idMcp from './id/mcp.md';
import idViewer from './id/viewer.md';
import idTelemetry from './id/telemetry.md';
import idCodingAgents from './id/integrations/coding-agents.md';
import idAgentSkill from './id/integrations/agent-skill.md';
import idClaudeCode from './id/integrations/claude-code.md';
import idCicd from './id/integrations/ci.md';
import idDelegate from './id/integrations/delegate.md';
import idAcp from './id/integrations/acp.md';
import idCopilotCli from './id/integrations/copilot-cli.md';
import idContributing from './id/contributing.md';
import idFaq from './id/faq.md';

const idDocs: CompleteLocalizedDocs = {
  'quickstart': idQuickstart,
  'review': idReview,
  'scan': idScan,
  'advanced-configuration': idAdvancedConfiguration,
  'installation': idInstallation,
  'configuration': idConfiguration,
  'chatgpt-preview': idChatGPTPreview,
  'cli-reference': idCliReference,
  'review-rules': idReviewRules,
  'reviewing-requirements': idReviewingRequirements,
  'architecture': idArchitecture,
  'tools': idTools,
  'mcp': idMcp,
  'viewer': idViewer,
  'telemetry': idTelemetry,
  'coding-agents': idCodingAgents,
  'agent-skill': idAgentSkill,
  'claude-code': idClaudeCode,
  'cicd': idCicd,
  'delegate': idDelegate,
  'acp': idAcp,
  'copilot-cli': idCopilotCli,
  'contributing': idContributing,
  'faq': idFaq,
};

export default idDocs;
