---
title: 快速开始
sidebar:
  order: 3
---

几分钟内跑通第一次代码评审。

## 前置条件 {#prerequisites}

- **Git ≥ 2.41**
- **Node.js ≥ 18**
- **LLM API key**（使用[委托模式](../integrations/delegate/)时不需要）

## 第 1 步 —— 安装 CLI {#step-1-install-the-cli}

```bash
npm install -g @alibaba-group/open-code-review
```

```bash
ocr version
```

> 更多方式见 [安装](../installation/)。

## 第 2 步 —— 配置 LLM {#step-2-configure-an-llm}

> 如果你使用的是[委托模式](../integrations/delegate/)（如在 Claude Code 中运行），宿主 agent 会提供模型 —— 可直接跳到第 4 步。

```bash
ocr config provider
```

它会让你选择一个内置或自定义 provider、填入 API key、挑选 model，保存到配置文件后自动运行一次 `ocr llm test` 验证端点。之后想换模型：

```bash
ocr config model
```

### 备选:非交互命令 {#alternative-non-interactive-command}

在 CI 或无 TUI 的环境里,用 `ocr config set` 直接写入同一份配置:

```bash
ocr config set provider                    anthropic
ocr config set model                       claude-opus-5-5
ocr config set providers.anthropic.api_key sk-ant-xxxxxxxxxx
```

## 第 3 步 —— 测试连通性 {#step-3-test-connectivity}

```bash
ocr llm test
```

如果报出 `no valid LLM endpoint configured` 这类错误,请重新检查第 2 步的配置。 401 / 403 表示 token 错误或已过期。

## 第 4 步 —— 运行第一次评审 {#step-4-run-your-first-review}

进入任意 Git 仓库并运行：

```bash
cd path/to/your-repo

# 工作区模式 —— 评审 staged + unstaged + untracked 变更（默认）
ocr review

# 分支区间 —— 评审 feature-branch 与 main 分叉后的变更（合并基准模式）
ocr review --from main --to feature-branch

# 单个 commit —— 评审该 commit 引入的 diff
ocr review --commit abc123
```

> `ocr review` 的完整参数（并发调优、输出格式、audience模式、背景上下文等）及其他所有子命令见 [CLI 参考](../cli-reference/)。

### 想先看看会评审什么？ {#want-to-see-what-would-be-reviewed-first}

```bash
ocr review --preview              # 工作区
ocr review -c abc123 --preview    # commit
```

### 面向系统的 JSON 输出 {#json-output-for-systems}

`--audience agent` 屏蔽人性化的进度 UI,让 stdout 只剩 JSON / 最终摘要 —— 正是上游 agent 或 CI 脚本所需。

```bash
ocr review --format json --audience agent > review.json
```

## 另见 {#see-also}

- [安装](../installation/) —— 全部安装方式与 OCR 的状态目录。
- [配置](../configuration/) —— 每个环境变量、config key 与内置 provider。
- [CLI 参考](../cli-reference/) —— 每个子命令、参数与输出模式。
- [评审规则](../review-rules/) —— 自定义评审内容。
- [集成](../integrations/coding-agents/) —— 在编程 Agent 或 [CI](../integrations/ci/) 中使用 OCR。
- [FAQ](../faq/) —— 已知错误与对策。
