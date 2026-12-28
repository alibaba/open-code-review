---
title: Agent Skills
---

先选择编程 Agent，再选择由谁执行审查。两种模式都需要 Git 2.41+ 和 `ocr` CLI。 [编程 Agent](../integrations/coding-agents/)

## 安装

在希望 skill 可用的项目内运行：

```bash
npx skills add alibaba/open-code-review --skill open-code-review
```

这从
[skills registry](https://github.com/alibaba/open-code-review/blob/main/skills/open-code-review/SKILL.md)
安装 skill 目录并放入项目，使任何尊重 skills 约定的编码 agent 在下次调用时加载
它。重新运行该命令以更新 skill 到最新版本。

> **前置条件：** 原生模式需要在本地配置 OCR 模型提供商，请勿将凭证粘贴到对话中。
> 若缺少 `ocr`，skill 的故障排查说明包含通过
> `npm install -g @alibaba-group/open-code-review` 安装的步骤。
> 只有 GitHub PR 模式还需要 Python 3 和已认证的 `gh`。见[配置](../../configuration/)。

## 发起审查 {#usage}

```text
请用 open-code-review 审查我本地的代码变更。
```

要复用 Agent 订阅，请指定 `open-code-review-delegate`。仍受 Agent 自身的用量和费用限制。

```bash
npx skills add alibaba/open-code-review --skill open-code-review-delegate
```

```text
请用 open-code-review-delegate 审查我本地的代码变更。
```

[GitHub PR](https://github.com/alibaba/open-code-review/blob/main/skills/open-code-review/SKILL.md) · [常见问题](../faq/)

<details>
<summary>手动安装</summary>

若想全局安装 skill 而非按项目，把文件夹复制进你的 skills 目录：

```bash
mkdir -p ~/.claude/skills
cp -R /path/to/open-code-review/skills/open-code-review ~/.claude/skills/
```

这使 skill 在机器上每个项目可用。

</details>

### Google Antigravity

两种 Skill 都需要 Git 2.41 或更高版本和本地 `ocr` 命令行工具。

```bash
agy plugin install https://github.com/alibaba/open-code-review
```

如需从本地仓库安装，在 OCR 仓库根目录运行 `bash .antigravity-plugin/install-local.sh`（Windows 使用 Git Bash）。脚本会从 `HEAD` 提取插件文件并安装。

运行 `agy plugin list --json` 确认两个 Skill 均已安装，然后在要评审的项目目录中运行 `agy`。如果已打开的 CLI 会话中还看不到评审命令，运行 `/skills reload` 刷新命令列表。

- `/open-code-review` 使用 OCR 中配置的模型评审代码。
- `/open-code-review-delegate` 使用当前 Antigravity 会话的模型评审代码并报告结果。在[委托模式](https://open-codereview.ai/docs/delegate)下，本地 `ocr` 负责筛选文件并提供评审规则。

[编程 Agent](../integrations/coding-agents/) · [委托模式](../integrations/delegate/)
