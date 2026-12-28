---
title: 快速开始
---

在 Git 仓库中完成第一次审查。两种方式都需要 Git 2.41+ 和 `ocr` CLI。

<!-- agent -->

## 1. 安装 Skills {#install-skills}

在项目目录运行以下命令，选择你使用的 Agent（如 Claude Code、Codex 或 Cursor），再按下一步的说明选择 Skill。

```bash
npx skills add alibaba/open-code-review
```

如果缺少 `ocr`，Agent 可在获得许可后安装。也可以[手动安装](../installation/)。

## 2. 选择由谁审查 {#choose-mode}

- **原生模式（推荐）** `open-code-review` — 由 OCR 专用审查 Agent 执行完整流程，包括问题定位和复核。首次使用前，在终端运行 `ocr config provider` 配置模型。
- **委托模式** `open-code-review-delegate` — 使用当前 Agent 的模型和额度，无需单独配置 OCR 凭证。

## 3. 在 Agent 中发起审查 {#ask-agent}

在 Agent 对话框中发送以下任一指令。使用委托模式时，把 `open-code-review` 换成 `open-code-review-delegate`。

**审查本地未提交的变更**

```text
请用 open-code-review 审查我本地的代码变更。
```

**审查 GitHub PR**

把示例链接换成目标 PR 的完整地址。审查 PR 需要已登录的 GitHub CLI（`gh`），原生模式还需要 Python 3。

```text
请用 open-code-review 审查这个 PR： https://github.com/alibaba/open-code-review/pull/2471
```

在 Agent 的回复中查看审查范围、发现的问题以及未能核实的部分。

[编程 Agent](../integrations/coding-agents/) · [委托模式](../integrations/delegate/) · [常见问题](../faq/)

<!-- cli -->

## 1. 安装 CLI {#step-1-install-the-cli}

```bash
npm install -g @alibaba-group/open-code-review
```

此命令需要 Node.js。也可选择[其他安装方式](../installation/)。

## 2. 配置模型 {#step-2-configure-an-llm}

```bash
ocr config provider
```

按提示选择供应商、完成认证并选择模型。OCR 会自动测试连接。

## 3. 发起审查 {#step-4-run-your-first-review}

根据审查范围选择一条命令。OCR 会向模型供应商发送变更及相关代码。

```bash
ocr review  # 审查本地未提交的变更
```

```bash
ocr review --commit HEAD  # 审查最近一次提交
```

```bash
ocr review --from main  # 审查当前分支相对 main 的已提交变更
```

在所选命令后加 `--preview` 可预览范围，不调用模型，例如 `ocr review --preview`。

终端会显示问题所在的文件、行号和审查摘要。例如：

```text
─── src/checkout.ts:24 ───
An empty cart passes this check.
[ocr] Summary: 1 file(s) reviewed, 1 comment(s), ...
```

[代码审查](../review/) · [全量扫描](../scan/) · [会话查看器](../viewer/) · [常见问题](../faq/)
