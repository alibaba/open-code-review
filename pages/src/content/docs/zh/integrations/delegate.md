---
title: 委托模式
sidebar:
  order: 5
---

OCR 负责确定性工程（文件筛选、规则解析），宿主 Agent 使用自身的 LLM 能力执行实际的代码审查。OCR 端无需配置 LLM。

## 何时使用委托模式

委托模式专为订阅制 AI 编码代理设计 — 如 Claude Code、Codex、Cursor、Open Code、Qoder 等。这些工具已内置 LLM 订阅额度，使用委托模式可以直接复用宿主 Agent 的订阅额度进行代码审查，无需额外配置模型或 API Key。

适用于以下场景：

1. 你的 AI 编码代理使用订阅制，希望复用已有额度进行代码审查 — 无需额外配置 API Key 或模型端点。
2. 你只需要 OCR 的工程脚手架 — 文件过滤、规则解析、排除逻辑 — 由宿主 Agent 负责所有 LLM 推理。
3. 你正在构建自定义 Agent 流水线，需要结构化输入（文件列表 + 规则）作为自身审查步骤的输入。

## 前置条件

需要安装 `ocr` CLI：

```bash
which ocr || npm install -g @alibaba-group/open-code-review
```

无需配置 LLM（`ocr config set …` 或环境变量）— 委托模式在 OCR 端不调用任何 LLM。

## 安装 Skill / Command

### Claude Code — Command

```bash
mkdir -p .claude/commands
curl -o .claude/commands/delegate-review.md \
  https://raw.githubusercontent.com/alibaba/open-code-review/main/plugins/open-code-review/claude-code/commands/delegate-review.md
```

`/delegate-review` 默认以 JSON 格式获取 `ocr delegate preview` 和 `ocr delegate rule`
的输出，两次调用使用相同的 Git 修订参数。可用 `--format text` 选择文本输出。
命令默认对已验证的 High 和 Medium 级问题自动应用安全、明确且适用于当前工作区的修复。
请求“只审查”或“不修改文件”时，命令不修改工作区中的任何文件。

### 任意 Agent — Skill

```bash
npx skills add alibaba/open-code-review --skill open-code-review-delegate
```

或手动复制：

```bash
cp -R /path/to/open-code-review/skills/open-code-review-delegate ~/.claude/skills/
```

## 工作流程

### 第 1 步：Preview — 确定审查范围

```bash
ocr delegate preview [--from <ref> [--to <ref>]] [--commit <hash>] [--exclude <patterns>]
```

输出内容：

- **mode** — workspace / range / commit
- **ref 元数据** — from、to、commit、merge\_base
- **可审查文件列表** — 路径、状态、插入/删除行数
- **已排除文件** — 及排除原因

常见用法：

| 场景 | 命令 |
|------|------|
| 工作区变更 | `ocr delegate preview` |
| 分支对比 | `ocr delegate preview --from main --to feature` |
| 当前分支相对 main | `ocr delegate preview --from main` |
| 单次提交 | `ocr delegate preview -c abc123` |

### 第 2 步：获取文件规则

```bash
ocr delegate rule [--from <ref> [--to <ref>]] [--commit <hash>] <path1> <path2> ...
```

传入第 1 步中的可审查文件路径。输出按规则内容分组 — 共享相同规则的文件归为一组，避免重复。

在范围或单次提交模式下，`rule` 需要识别语言时会读取目标 Git 修订中的文件内容。OCR 从
`--rule` 指定的文件以及本地项目和用户设置读取规则配置。

### 第 3 步：获取 diff

根据第 1 步的模式和引用信息选择 diff 命令。审查中的所有 Git 调用均使用 `git --no-pager`。

以下 diff 命令关闭外部 diff 程序、文本转换和颜色输出，以获取纯文本补丁。

**Range 模式**（有 merge\_base）：
```bash
git --no-pager --literal-pathspecs diff --no-ext-diff --no-textconv --no-color --find-renames --end-of-options <merge_base>..<to> -- "<path>"
```

**Commit 模式**：
```bash
git --no-pager --literal-pathspecs show --no-ext-diff --no-textconv --no-color --find-renames --diff-merges=first-parent --end-of-options <commit> -- "<path>"
```

**Workspace 模式**：
```bash
git --no-pager --literal-pathspecs diff --no-ext-diff --no-textconv --no-color --find-renames --end-of-options <base> -- "<path>"        # 已跟踪文件
git --no-pager --literal-pathspecs ls-files -z --others --exclude-standard -- "<path>"
cat -- "<path>"                     # 新的未跟踪文件
```

将 `HEAD` 用作 `<base>`；如果分支尚无提交，则使用以空输入执行 `git --no-pager hash-object -t tree --stdin` 返回的哈希。通过未跟踪文件列表区分未跟踪文件和已暂存的新增文件。

查询上下文：

```bash
git --no-pager --literal-pathspecs log --no-color --oneline -- "<path>"
git --no-pager --literal-pathspecs blame --no-textconv -- "<path>"
git --no-pager show --no-ext-diff --no-textconv --no-color --end-of-options "<ref>:<path>"
```

较大的 diff 可在对应模式的命令中添加 `--output="<absolute-diff-file>"`。选择仓库外的唯一绝对路径，并先创建父目录。后续文件读取工具使用同一路径：

```bash
git --no-pager --literal-pathspecs diff --no-ext-diff --no-textconv --no-color --find-renames --output="<absolute-diff-file>" --end-of-options <merge_base>..<to> -- "<path>"
```

Git 以退出码 0 结束后，分块读取并审查整个文件，再删除临时文件。命令失败或超时时，重试或标为 `skipped` 并记录错误。输出意外为空时，重新运行 preview 并核对。

### 第 4 步：审查每个文件

对每个可审查文件：

1. 获取其 diff（第 3 步）
2. 参照匹配的规则组（第 2 步）作为审查清单
3. 进行深入审查，按需探索上下文

将 preview 中每个可审查的 `(path, status)` 标为 `reviewed` 或 `skipped`，为跳过的
条目说明原因。报告中的 `total_files` 使用可审查条目数（JSON 中的
`reviewable_count`），并列出 `reviewed_files`、`skipped_files` 和 `coverage_rate`。

### 第 5 步：报告

斜杠命令会报告从 Critical 到 Low 各级已验证的发现。证据不足以得出结论的发现会单列在
**Uncertain** 下，并说明还需要哪些证据。报告也会汇总预览时排除的文件及原因。
命令还会在 **Impact** 中说明影响行为或兼容性的重要变更，包括有意引入的变更。

Skill 仅在收到修复请求时应用修复，并按以下标准报告各严重程度的发现。

- **Critical/High** — Bug、安全问题、数据丢失风险。始终报告。
- **Medium** — 性能问题、错误处理缺失。附带上下文报告。
- **Low** — 风格建议、细微改进。静默丢弃，除非确有价值。

## 子命令参考

| 命令 | 用途 |
|------|------|
| `ocr delegate preview` | 列出可审查文件 + mode/ref 元数据 |
| `ocr delegate rule <path...>` | 按内容分组解析审查规则 |

## 通用标志

两个子命令都支持将 `--from main` 作为 `--from main --to HEAD` 的简写。范围审查比较 `merge-base(from, to)..to`，不包含暂存、未暂存和未跟踪改动；省略范围及提交标志则使用工作区模式。向 `preview` 和 `rule` 传入相同的范围或提交标志，以使用相同目标。范围标志与提交标志互斥。

| 标志 | 描述 |
|------|------|
| `--from <ref>` | Range 模式的源引用 |
| `--to <ref>` | Range 模式的目标引用；指定 `--from` 时默认取 `HEAD` |
| `-c, --commit <hash>` | 单次提交模式 |
| `--repo <path>` | 仓库根目录（默认：cwd） |
| `--rule <path>` | 自定义 rule.json 路径 |
| `--exclude <patterns>` | 逗号分隔的排除模式 |
| `-b, --background <text>` | 业务上下文 |
| `-B, --background-file <path>` | 从 Markdown 文件读取业务上下文（优先于 `-b`） |
| `-f, --format <text\|json>` | 自 OCR v1.9.0 起支持的输出格式参数。直接调用 CLI 时默认使用 `text`。 |

## 与其他集成方式的对比

| 模式 | 谁调用 LLM？ | 适用场景 |
|------|-------------|----------|
| [Agent Skill](../agent-skill/) | OCR | Agent 调用 `ocr review`，OCR 驱动完整审查 |
| [Command（Claude Code）](../claude-code/) | OCR | Claude Code 中的斜杠命令，OCR 驱动审查 |
| **委托模式** | 宿主 Agent | OCR 提供脚手架，Agent 驱动审查 |

## 另请参阅

- [Agent Skill](../agent-skill/) — OCR 代表 Agent 驱动完整审查。
- [Command（Claude Code）](../claude-code/) — 斜杠命令风格，含自动修复。
