---
title: Command（Claude Code Plugin）
sidebar:
  order: 2
---

安装随插件提供的命令，即可在 [Claude Code](https://docs.anthropic.com/en/docs/claude-code)
内使用 OCR 评审代码。命令会逐条验证评审结果中的发现，并默认自动应用安全且适当的修复。

## 仓库里有什么

仓库在
[`plugins/open-code-review/claude-code/`](https://github.com/alibaba/open-code-review/tree/main/plugins/open-code-review/claude-code)
下提供 Claude Code plugin。命令 prompt 本体位于
[`plugins/open-code-review/claude-code/commands/review.md`](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/claude-code/commands/review.md)，
是下述工作流的权威依据。

## 安装

### 方式 1：plugin marketplace（推荐）

在 **Claude Code 内**运行这两条命令：

```bash
/plugin marketplace add alibaba/open-code-review
/plugin install open-code-review@open-code-review
```

这会注册 `/open-code-review:review` slash 命令，并保持可通过 `/plugin` 更新。

### 方式 2：直接复制命令文件

若想跳过 plugin marketplace，把命令文件直接放进 `.claude/commands/`。这会注册为
`/open-code-review`（无 `:review` 后缀）。

**项目级**（随仓库提交，团队共享）：

```bash
mkdir -p .claude/commands
curl -o .claude/commands/open-code-review.md \
  https://raw.githubusercontent.com/alibaba/open-code-review/main/plugins/open-code-review/claude-code/commands/review.md
```

**用户级**（机器上每个项目可用）：

```bash
mkdir -p ~/.claude/commands
curl -o ~/.claude/commands/open-code-review.md \
  https://raw.githubusercontent.com/alibaba/open-code-review/main/plugins/open-code-review/claude-code/commands/review.md
```

### 其他支持命令的 agent

命令文件是带单个 frontmatter 字段的纯 markdown——没有任何 Claude Code 专有
内容。如果你的 agent 支持类似的 **command** 约定（从目录加载为可调用命令的
markdown prompt），上面的文件复制方法就是安装路径：把 `open-code-review.md`
放进你的 agent 读取命令的目录，按你的 agent 调用命令的方式调用它。prompt 正文
与 agent 无关——它只告诉模型选哪些 `ocr` 参数以及如何分级输出。

> **提示：** 如果不想自行配置 LLM，可以试试[委托模式](../delegate/)——它让宿主
> agent（Claude Code）提供模型，无需额外的 LLM 配置。

## 使用

在 Claude Code 中按名调用命令。通过 plugin marketplace 安装的用
`/open-code-review:review`，直接复制文件的用 `/open-code-review`：

```
/open-code-review:review
/open-code-review:review review this PR against main
/open-code-review:review focus on race conditions in commit abc123
```

prompt 解析你的请求并选择正确的 `ocr review` 参数：无参数 → 工作区模式
（staged + unstaged + untracked），提到 commit → `--commit`，提到分支区间 →
`--from` / `--to`。你也可以直接透传 OCR 参数
（如 `/open-code-review:review --commit abc123` 或 `--from main --to feature`）。

## 命令做什么

1. **运行评审。** 用 `ocr review --audience agent --format json` 及请求中的相应参数
   运行评审。可通过 `--background` 提供需求背景。显式指定 `--format` 时使用指定的
   输出格式。等待时间会考虑 OCR 的超时设置、评审强度和批次数。
2. **验证并报告评审发现。** 对照评审对象逐条验证 OCR 的评审发现，保留原有严重程度
   （`critical`、`high`、`medium`、`low`）。按 **Reproduced（已复现）** 和
   **Uncertain（未确定）** 分组报告，并说明不确定的原因。只有被证据推翻的发现才省略。
   即使没有发现问题，也会报告评审覆盖情况和未覆盖的范围。
   针对提交或范围评审显式指定 `--analysis` 时，命令会单独呈现分析 Markdown，
   并分别报告分析的执行状态和模型报告的完成状态。
3. **修复。** 默认对已验证且需要修正的问题应用安全、明确的修复。当前工作区的
   相关代码须与评审时一致，修复也须保留现有修改。如果请求“只评审”或“不要修改文件”，
   命令不修改工作区中的任何文件。

如需调整命令的默认行为，可编辑本地 prompt。Claude Code 会在每次调用时重新读取该文件。

## 另见

- 如需在修复前先征求许可，可使用 [Agent Skill](../agent-skill/)。
