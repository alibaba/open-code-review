---
title: 委托模式
---

宿主 Agent 使用自己的模型审查代码。OCR 负责筛选文件并提供审查规则，无需在 OCR 中单独配置模型。

要复用 Agent 订阅，请指定 `open-code-review-delegate`。仍受 Agent 自身的用量和费用限制。

## 前置条件

需要安装 `ocr` CLI：

```bash
which ocr || npm install -g @alibaba-group/open-code-review
```

## 安装 Skill / Command

### 任意 Agent — Skill

```bash
npx skills add alibaba/open-code-review --skill open-code-review-delegate
```

或手动复制：

```bash
cp -R /path/to/open-code-review/skills/open-code-review-delegate ~/.claude/skills/
```

## 发起审查 {#usage}

```text
请用 open-code-review-delegate 审查我本地的代码变更。
```

### Claude Code — Command

```bash
mkdir -p .claude/commands
curl -o .claude/commands/delegate-review.md \
  https://raw.githubusercontent.com/alibaba/open-code-review/main/plugins/open-code-review/claude-code/commands/delegate-review.md
```

```text
/delegate-review
```

## 工作流程

宿主 Agent 用 `ocr delegate preview` 确认范围，用 `ocr delegate rule` 获取规则，再通过 Git 读取变更。报告中列出发现的问题和跳过的文件。

<details>
<summary>ocr delegate preview / ocr delegate rule</summary>

### 第 1 步：Preview — 确定审查范围

输出内容：

- **mode** — workspace / range / commit
- **ref 元数据** — from、to、commit、merge\_base
- **可审查文件列表** — 路径、状态、插入/删除行数
- **已排除文件** — 及排除原因

常见用法：

| 场景              | 命令                                            |
| ----------------- | ----------------------------------------------- |
| 工作区变更        | `ocr delegate preview`                          |
| 分支对比          | `ocr delegate preview --from main --to feature` |
| 当前分支相对 main | `ocr delegate preview --from main`              |
| 单次提交          | `ocr delegate preview -c abc123`                |

### 第 2 步：获取文件规则

```bash
ocr delegate rule [--from <ref> [--to <ref>]] [--commit <hash>] <path1> <path2> ...
```

传入第 1 步中的可审查文件路径。输出按规则内容分组 — 共享相同规则的文件归为一组，避免重复。

### 第 3 步：获取 diff

根据第 1 步的模式和引用信息选择 diff 命令。审查中的所有 Git 调用均使用 `git --no-pager`。

以下 diff 命令关闭外部 diff 程序、文本转换和颜色输出，以获取纯文本补丁。

**Range 模式**（有 merge\_base）：

```bash
git --no-pager diff --no-ext-diff --no-textconv --no-color <merge_base>..<to> -- "<path>"
```

**Commit 模式**：

```bash
git --no-pager show --no-ext-diff --no-textconv --no-color <commit> -- "<path>"
```

**Workspace 模式**：

```bash
git --no-pager diff --no-ext-diff --no-textconv --no-color HEAD -- "<path>"        # 已跟踪文件
cat "<path>"                     # 新的未跟踪文件
```

查询上下文：

```bash
git --no-pager log --no-color --oneline -- "<path>"
git --no-pager blame --no-textconv -- "<path>"
git --no-pager show --no-ext-diff --no-textconv --no-color "<ref>:<path>"
```

较大的 diff 可在对应模式的命令中添加 `--output="<absolute-diff-file>"`。选择仓库外的唯一绝对路径，并先创建父目录。后续文件读取工具使用同一路径：

```bash
git --no-pager diff --no-ext-diff --no-textconv --no-color --output="<absolute-diff-file>" <merge_base>..<to> -- "<path>"
```

Git 以退出码 0 结束后，分块读取并审查整个文件，再删除临时文件。命令失败或超时时，重试或标为 `skipped` 并记录错误。输出意外为空时，重新运行 preview 并核对。

### 第 4 步：审查每个文件

对每个可审查文件：

1. 获取其 diff（第 3 步）
2. 参照匹配的规则组（第 2 步）作为审查清单
3. 进行深入审查，按需探索上下文

将每个 preview 中的 `(path, status)` 标为 `reviewed` 或 `skipped`，为跳过的条目说明原因。报告中包含 `total_files`、`reviewed_files`、`skipped_files` 和 `coverage_rate`。

### 第 5 步：报告

按严重程度分类：

- **Critical/High** — Bug、安全问题、数据丢失风险。始终报告。
- **Medium** — 性能问题、错误处理缺失。附带上下文报告。
- **Low** — 风格建议、细微改进。静默丢弃，除非确有价值。

</details>

## 子命令参考

| 命令                          | 用途                             |
| ----------------------------- | -------------------------------- |
| `ocr delegate preview`        | 列出可审查文件 + mode/ref 元数据 |
| `ocr delegate rule <path...>` | 按内容分组解析审查规则           |

## 通用标志

两个子命令都支持将 `--from main` 作为 `--from main --to HEAD` 的简写。范围审查比较 `merge-base(from, to)..to`，不包含暂存、未暂存和未跟踪改动；省略范围及提交标志则使用工作区模式。向 `preview` 和 `rule` 传入相同的范围或提交标志，以使用相同目标。范围标志与提交标志互斥。

| 标志                           | 描述                                                |
| ------------------------------ | --------------------------------------------------- |
| `--from <ref>`                 | Range 模式的源引用                                  |
| `--to <ref>`                   | Range 模式的目标引用；指定 `--from` 时默认取 `HEAD` |
| `-c, --commit <hash>`          | 单次提交模式                                        |
| `--repo <path>`                | 仓库根目录（默认：cwd）                             |
| `--rule <path>`                | 自定义 rule.json 路径                               |
| `--exclude <patterns>`         | 逗号分隔的排除模式                                  |
| `-b, --background <text>`      | 业务上下文                                          |
| `-B, --background-file <path>` | 从 Markdown 文件读取业务上下文（优先于 `-b`）       |
| `-f, --format <format>` | 输出格式为 `text`（默认）或 `json`。脚本处理时用 `json`。 |
| `--max-git-procs <n>` | 并行 Git 进程数上限，默认为 16。 |

[编程 Agent](../integrations/coding-agents/) · [常见问题](../faq/)
