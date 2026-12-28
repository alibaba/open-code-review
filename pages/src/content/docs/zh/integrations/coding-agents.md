---
title: 编程 Agent
---

Open Code Review（OCR）支持通过平台插件和通用 Agent Skills 实现编程 Agent 集成。

先选择编程 Agent，再选择由谁执行审查。两种模式都需要 Git 2.41+ 和 `ocr` CLI。

## 选择编程 Agent {#choose-your-agent}

| 编程 Agent | 集成方式 | 安装说明 |
| --- | --- | --- |
| Claude Code | 斜杠命令 | [Claude Code 指南](../claude-code/) |
| GitHub Copilot CLI | Agent Skills | [GitHub Copilot CLI 指南](../copilot-cli/) |
| Codex | Agent Skills | [Codex 插件说明](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/README.md#codex) |
| Cursor | Agent Skills | [Cursor 插件说明](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/README.md#cursor) |
| Google Antigravity | Agent Skills | [Google Antigravity 安装说明](../agent-skill/#google-antigravity) |
| Kimi Code | 斜杠命令和 Agent Skills | [Kimi Code 插件说明](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/README.md#kimi-code) |
| MiniMax Code | Agent Skills | [MiniMax Code 安装说明](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/README.md#minimax-code) |
| OpenCode | 原生工具 | [OpenCode 集成指南](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/opencode/README.md) |
| QCA Forward | Agent Skill 和 Forward 模板 | [QCA Forward 集成指南](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/qca/README.md) |

## 选择审查模式 {#choose-a-review-mode}

- **由 OCR 审查。** OCR 使用[已配置的 LLM](../../configuration/)完成审查。
- **委托审查。** 宿主 Agent 使用自己的模型完成审查。OCR 筛选文件并提供审查规则。参见[委托模式](../delegate/)。

QCA Forward 使用委托模式。表中的其他集成均支持两种模式。

## 其他编程 Agent {#other-coding-agents}

如果你使用的 Agent 支持 Agent Skills 且能运行本地命令，可以按照 [Agent Skill 指南](../agent-skill/)安装通用审查 Skill。
