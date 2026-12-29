// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

/* Portuguese docs content bundle — loaded on demand via loadLanguageContent in index.ts. */

import type { CompleteLocalizedDocs } from './types';

import ptQuickstart from './pt/quickstart.md';
import ptReview from './pt/review.md';
import ptScan from './pt/scan.md';
import ptAdvancedConfiguration from './pt/advanced-configuration.md';
import ptInstallation from './pt/installation.md';
import ptConfiguration from './pt/configuration.md';
import ptChatGPTPreview from './pt/chatgpt-preview.md';
import ptCliReference from './pt/cli-reference.md';
import ptReviewRules from './pt/review-rules.md';
import ptReviewingRequirements from './pt/reviewing-requirements.md';
import ptArchitecture from './pt/architecture.md';
import ptTools from './pt/tools.md';
import ptMcp from './pt/mcp.md';
import ptViewer from './pt/viewer.md';
import ptTelemetry from './pt/telemetry.md';
import ptCodingAgents from './pt/integrations/coding-agents.md';
import ptAgentSkill from './pt/integrations/agent-skill.md';
import ptClaudeCode from './pt/integrations/claude-code.md';
import ptCicd from './pt/integrations/ci.md';
import ptDelegate from './pt/integrations/delegate.md';
import ptAcp from './pt/integrations/acp.md';
import ptCopilotCli from './pt/integrations/copilot-cli.md';
import ptContributing from './pt/contributing.md';
import ptFaq from './pt/faq.md';

const ptDocs: CompleteLocalizedDocs = {
  'quickstart': ptQuickstart,
  'review': ptReview,
  'scan': ptScan,
  'advanced-configuration': ptAdvancedConfiguration,
  'installation': ptInstallation,
  'configuration': ptConfiguration,
  'chatgpt-preview': ptChatGPTPreview,
  'cli-reference': ptCliReference,
  'review-rules': ptReviewRules,
  'reviewing-requirements': ptReviewingRequirements,
  'architecture': ptArchitecture,
  'tools': ptTools,
  'mcp': ptMcp,
  'viewer': ptViewer,
  'telemetry': ptTelemetry,
  'coding-agents': ptCodingAgents,
  'agent-skill': ptAgentSkill,
  'claude-code': ptClaudeCode,
  'cicd': ptCicd,
  'delegate': ptDelegate,
  'acp': ptAcp,
  'copilot-cli': ptCopilotCli,
  'contributing': ptContributing,
  'faq': ptFaq,
};

export default ptDocs;
