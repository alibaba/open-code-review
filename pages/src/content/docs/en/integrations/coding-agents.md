---
title: Coding Agent Integrations
sidebar:
  order: 0
---

Open Code Review (OCR) provides coding agent integrations through platform-specific plugins and portable Agent Skills.

## Choose your agent

| Agent | Integration | Setup |
| --- | --- | --- |
| Claude Code | Slash commands | [Claude Code guide](../claude-code/) |
| GitHub Copilot CLI | Skills | [Copilot CLI guide](../copilot-cli/) |
| Codex | Skills | [Codex setup](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/README.md#codex) |
| Cursor | Skills | [Cursor setup](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/README.md#cursor) |
| Google Antigravity | Skills | [Antigravity setup](../agent-skill/#google-antigravity) |
| Kimi Code | Slash commands and skills | [Kimi Code setup](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/README.md#kimi-code) |
| OpenCode | Native tools | [OpenCode guide](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/opencode/README.md) |
| QCA Forward | Skill and template | [QCA Forward guide](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/qca/README.md) |

## Choose a review mode

- **OCR-managed review.** OCR performs the review using its [configured LLM](../../configuration/).
- **Delegated review.** The host agent reviews with its own model. OCR selects files and supplies review rules. See [Delegation Mode](../delegate/).

QCA Forward uses delegated review. Every other integration in the table supports both modes.

## Other coding agents

For other agents that support Agent Skills and local command execution, follow the [Agent Skill guide](../agent-skill/).
