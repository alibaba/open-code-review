---
title: CLI 参考
sidebar:
  order: 6
---

每个 `ocr` 子命令、参数与退出行为的完整参考。

## 全局用法

```text
OpenCodeReview - AI-Powered Code Review CLI

Usage:
  ocr [command]

Commands:
  review, r    Start a code review
  rules        Inspect and debug review rules
  config       Manage configuration settings
  llm          LLM utility commands
  viewer       Start the WebUI session viewer
  session, sessions  List and inspect saved review sessions
  version      Show version information

Examples:
  ocr review --from master --to dev        Review diff range
  ocr review --commit abc123               Review a single commit
  ocr review --background "Focus on auth"                                           Review with inline context
  ocr review -B ./docs/requirements.md                                              Review with context file
  ocr config provider                      Interactive provider setup
  ocr config model                         Interactive model selection
  ocr config set llm.model opus-4-6        Set a config value
  ocr llm test                             Test LLM connectivity
  ocr llm providers                        List built-in providers
  ocr session list                         List saved review sessions
  ocr version                              Show version info

Use "ocr review -h" for more information about review.
Use "ocr rules -h" for more information about rules.
Use "ocr config" for more information about config.
Use "ocr llm" for more information about LLM utilities.
Use "ocr session -h" for more information about session inspection.

GitHub: https://github.com/alibaba/open-code-review
```

## 全局参数

所有命令均可使用，且放在子命令前后皆可
（`ocr --color=never review` 与 `ocr review --color=never` 等价）。

| 参数                            | 默认值 | 说明                                                                                                                                        |
| ------------------------------- | ------ | ------------------------------------------------------------------------------------------------------------------------------------------- |
| `--color <auto\|always\|never>` | `auto` | 何时输出 ANSI 颜色。`auto` 仅在 stdout 是终端时着色，因此管道或重定向得到的是纯文本。`always` 会在管道中保留颜色（便于配合 `\| less -R`）。 |

当 stdout 不是终端时，文本输出始终为纯文本，因此可以安全地通过管道传递：

```bash
ocr review --commit HEAD | gh issue comment 123 --body-file -
```

`TERM=dumb` 同样会关闭颜色。

## 命令总览

| 命令                                   | 别名                                                 | 作用                                                                                                            |
| -------------------------------------- | ---------------------------------------------------- | --------------------------------------------------------------------------------------------------------------- |
| `ocr review`                           | `ocr r`                                              | 运行代码评审并输出评论。                                                                                        |
| `ocr scan`                             | `ocr s`                                              | 无需 Git diff，扫描完整文件。                                                                                   |
| `ocr rules check <file>`               | —                                                    | 显示某文件路径适用哪条规则及其来源。                                                                            |
| `ocr config set <key> <value>`         | —                                                    | 将一个配置值持久化到 `~/.opencodereview/config.json`。                                                          |
| `ocr config unset <key>`               | —                                                    | 清除一个已保存的配置值（`provider`、`max_tokens`、`effort`、`custom_providers.<name>`、`mcp_servers.<name>`）。 |
| `ocr config provider`                  | —                                                    | 交互式 provider 配置 TUI。                                                                                      |
| `ocr config model`                     | —                                                    | 交互式 model 选择 TUI。                                                                                         |
| `ocr llm test`                         | —                                                    | 发送一条简短 chat 请求以验证配置的端点。                                                                        |
| `ocr llm providers`                    | —                                                    | 列出所有内置 LLM provider。                                                                                     |
| `ocr session list`                     | `ocr sessions list`, `ocr session ls`                | 列出已保存的评审会话。                                                                                          |
| `ocr session show <id>`                | `ocr sessions show <id>`                             | 查看单个会话及其逐文件检查点。                                                                                  |
| `ocr session comments <id>`            | `ocr sessions comments <id>`                         | 输出单个会话中记录的评审评论。                                                                                  |
| `ocr session compare <before> <after>` | `ocr session diff <before> <after>`                  | 对比两个会话的问题：新增、仍存在、已解决、未评审。                                                              |
| `ocr session export [id]`              | —                                                    | 将单个会话导出为自包含的 HTML 文件。                                                                            |
| `ocr session rm <id>`                  | `ocr session delete <id>`, `ocr session remove <id>` | 删除一个已保存的评审会话。                                                                                      |
| `ocr viewer`                           | —                                                    | 启动用于历史评审会话的本地 Web UI（`localhost:5483`）。                                                         |
| `ocr version`                          | —                                                    | 打印版本、commit、平台、构建日期与 GitHub URL。                                                                 |

`ocr` 和 `ocr -h` 打印顶层用法。每个子命令也接受 `-h` / `--help`。

## `ocr review`

主命令。解析 Git diff，把语义相关的文件分组，为每组分发一个子 agent，收集评审评论并打印。
`review` 和 `scan` 的最终报告在文本、JSON 和 SARIF 三种格式中都按严重程度从低到高列出问题：`low`、`medium`、`high`、`critical`。
未指定严重程度或严重程度无法识别的问题排在 `low` 之前。同一级别的问题保留本次运行的收集顺序；由于是并行执行，多次运行的顺序可能不同。

### 概要

```text
ocr review [flags]
ocr r      [flags]   (alias)
```

若不传任何参数，OCR 以**工作区模式**运行——评审当前目录所在仓库中所有 staged +
unstaged + untracked 变更。

### 参数

| 参数                               | 简写 | 默认            | 说明                                                                                                                                                                                                                                                                                                                                |
| ---------------------------------- | ---- | --------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--repo <path>`                    | —    | 当前目录        | Git 仓库根。                                                                                                                                                                                                                                                                                                                        |
| `--from <ref>`                     | —    | —               | diff 起始 ref（如 `main`）。                                                                                                                                                                                                                                                                                                        |
| `--to <ref>`                       | —    | —               | diff 结束 ref（如 `feature-branch`）。设置后 OCR 计算 `merge-base(from, to)..to`。只传 `--from` 而省略 `--to` 时默认取 `HEAD`（仅评审已提交改动，等价于 `git diff <from>...HEAD`）。                                                                                                                                                |
| `--commit <sha>`                   | `-c` | —               | 评审单个 commit（相对其父）。                                                                                                                                                                                                                                                                                                       |
| `--preview`                        | `-p` | `false`         | 运行过滤流水线但跳过 LLM。打印文件列表与排除原因。支持 `--format json`；不支持 `--format sarif`（预览没有已完成的发现可供输出）。                                                                                                                                                                                                   |
| `--no-filter`                      | —    | `false`         | 保留所有评审评论，并跳过每个子任务的 `REVIEW_FILTER_TASK` LLM 后处理调用。子任务评审单个文件或一组相关文件。                                                                                                                                                                                                                        |
| `--resume <session-id>`            | —    | —               | 从之前兼容的区间、单 commit 或工作区评审会话恢复。                                                                                                                                                                                                                                                                                  |
| `--format <fmt>`                   | `-f` | `text`          | `text`（人类可读）、`json`（机器可读的评论数组）或 `sarif`（用于 GitHub Code Scanning 的 SARIF 2.1.0 报告）。                                                                                                                                                                                                                       |
| `--output <path>`                  | `-o` | 标准输出        | 将评审结果写入 UTF-8 文件（`-` 表示标准输出）。首次写入时惰性创建文件，运行失败不会截断已有文件；文本格式自动剥离 ANSI 颜色码。                                                                                                                                                                                                     |
| `--audience <who>`                 | —    | `human`         | `human` 流式输出进度行（`--format` 为 `json`/`sarif` 时输出到 stderr，使 stdout 保持为单个可解析文档）；`agent` 完全抑制进度行，只打印最终摘要 / JSON。                                                                                                                                                                             |
| `--background <text>`              | `-b` | —               | 注入 plan + main prompt 的可选需求 / 业务上下文。                                                                                                                                                                                                                                                                                   |
| `--background-file <path>`         | `-B` | —               | 用作评审背景的 Markdown 文件路径。与 `--background` 同时设置时，文件优先，内联文本被忽略。                                                                                                                                                                                                                                          |
| `--exclude <patterns>`             | —    | —               | 逗号分隔的 gitignore 风格排除模式；与 `rule.json` 的 excludes 合并。                                                                                                                                                                                                                                                                |
| `--concurrency <n>`                | —    | `8`             | 并行评审的最大子任务数。                                                                                                                                                                                                                                                                                                            |
| `--timeout <minutes>`              | —    | `15`            | 每个子任务的时间预算，包括 LLM 调用、工具执行和重试等待。`0` 关闭任务期限，但不关闭请求超时。单次请求超时独立设置：`OCR_LLM_TIMEOUT` 或 provider 的 `timeout_sec`，单位秒（默认 `300`）。按 effort 评审轮数线性缩放（如 low/medium/high 分别为 15/30/45 分钟）。                                                                    |
| `--rule <path>`                    | —    | —               | 自定义 JSON 评审规则文件路径。覆盖项目级与全局 `rule.json`。                                                                                                                                                                                                                                                                        |
| `--max-tools <n>`                  | —    | 模板默认        | 每个子任务的最大工具调用轮数。`0` 用模板默认（`100`）；1–49 会被上调到 `50`；解析后的正值会精确设置上限。                                                                                                                                                                                                                           |
| `--max-tokens <n>`                 | —    | 配置或模板默认  | Review 和 Analysis 每个子任务的提示词（输入）token 上限；模板默认值为 `200000`。仅在本次运行中覆盖已保存的 `max_tokens` 设置。不改变输出上限，见 `MAX_COMPLETION_TOKENS`。                                                                                                                                                          |
| `--analysis`                       | —    | 关闭            | 新评审支持对工作区未提交的变更、单个提交或提交区间并行分析行为变化及其影响。显式启用工作区分析时，Review 和 Analysis 共用启动时捕获的快照，不读取之后的编辑。仅支持 `text` 和 `json`，不支持 SARIF，也不能与 `--preview` 或 `--resume` 同用。Analysis 最多调查 300 轮，不受 `--max-tools` 限制；预算耗尽时最多再用一轮提交报告，不再调查。Analysis 失败或跳过不改变 Review 的退出状态。 |
| `--analysis-max-tokens-budget <n>` | —    | `0`（无限制）   | 为 Analysis 单独设置输入和输出 token 总量的软上限。除 Review 的模型请求外，Analysis 可同时发起一个额外请求。JSON 输出中的 `analysis_meta.usage` 和 `analysis_meta.execution_status` 分别记录用量和执行状态。                                                                                                                        |
| `--max-tokens-budget <n>`          | —    | `0`（无限制）   | 限制本次评审的输入 + 输出 token 总量。每次 LLM 轮次前都会检查：已超出预算的子任务会获得最后一轮来提交发现，并记为 `failed(budget)`；不再分发新的子任务，CLI 会输出已有结果。                                                                                                                                                        |
| `--effort <level>`                 | —    | 配置或 `medium` | 评审投入档位：`low` = 1 轮 main 循环，`medium` = 2 轮（默认），`high` = 3 轮。轮数越多召回越高、耗时与 token 也越多。可用 `ocr config set effort <level>` 持久化。                                                                                                                                                                  |
| `--provider <name>`                | —    | —               | 为本次运行选择已配置的 provider。支持 `providers` 和 `custom_providers` 中的名称。                                                                                                                                                                                                                                                  |
| `--model <name>`                   | —    | —               | 为本次运行覆盖已解析出的 LLM model（如 `claude-opus-5-5`）。                                                                                                                                                                                                                                                                        |
| `--max-git-procs <n>`              | —    | `16`            | Review 和 Analysis 合计可同时运行的 Git 子进程数上限。                                                                                                                                                                                                                                                                              |

> 模式参数互斥：传 `--from`/`--to`，或 `--commit`，或都不传（工作区模式）。
> 混用会直接报错。
> 工作区快照包含已跟踪文件和未被 Git 忽略的未跟踪文件，不修改仓库的索引、引用或对象库。快照模式不启动无法固定读取内容的外部 MCP 工具。新评审若无法可靠捕获快照，Review 改读实时工作区，Analysis 则给出诊断。
> `--resume` 支持区间、单 commit 与工作区评审，不能与 `--preview` 同时使用。

### 单次运行的 LLM 选择

`review` 和 `scan` 都接受 `--provider` 与 `--model`。这些覆盖仅作用于当前调用，
不会修改已保存的配置：

```bash
ocr review --provider anthropic --model claude-opus-5-5 --format json
ocr scan --provider openai-responses --model gpt-6.2-sol --format json
```

显式 `--provider` 会在常规来源解析前，从已保存的 `providers` 或 `custom_providers`
中选择条目。不传 `--provider` 时，OCR 保持原有来源顺序：已保存的配置、完整的
`OCR_LLM_*` 环境配置、完整的 Claude Code 环境配置、shell rc 文件。`--model` 会覆盖
最终选中来源中的 model，但不会改变来源顺序。不完整的策略会继续回退，而不会与其他策略
混合。选中的内置 provider 仍可从其支持的环境变量读取凭据。

对于内置 provider，`--model` 不受 `ocr config model` 的建议模型列表限制。
如果模型既不在内置列表中，也不在 `providers.<name>.models` 中，OCR 会向 stderr
输出警告，并交由 provider 验证。自定义 provider 仍遵循原有的 `--model` 校验规则。

### 模式

#### 工作区模式（默认）

```bash
ocr review
```

OCR 从两条 git 命令组装工作树变更：

- 通过 `git diff HEAD` 获取已跟踪变更（staged + unstaged 合并对比 `HEAD`；
  若为空则回退到 `git diff --staged`）
- 通过 `git ls-files --others --exclude-standard` 获取 untracked 文件，从磁盘
  读取并作为整文件新增处理

这通常是 commit 前你想要的。如需更小的范围，请选择性暂存。

#### 区间模式

```bash
ocr review --from main --to feature-branch
```

OCR 计算 `merge-base(main, feature-branch)..feature-branch`，因此你只看到
feature 分支*引入*的 diff——而非分支切出后落到 `main` 上的无关变更。

#### Commit 模式

```bash
ocr review --commit abc123
ocr review -c abc123
```

评审 `git show abc123` 产生的 diff（即该 commit 引入的变更）。

评审单个提交或提交区间时，Review 和 Analysis 都按目标提交（`--commit` 指定的提交或 `--to` 解析出的提交）根目录下的 `.gitignore` 过滤变更清单，不读取当前工作树的规则。被忽略的文件仍可能被 Analysis 作为上下文读取；要禁止读取，请使用 `--exclude`。

在部分克隆中，Analysis 优先读取本地对象。如果本地缺少所需的 blob，且 Git 的按需获取和传输设置允许，Git 会从配置的 promisor 远端获取该对象。Analysis 读取未变更的文件作为上下文时也遵循这一规则。Analysis 会禁用 Git 自身的凭据提示。如果使用自定义 SSH 命令或凭据助手，请将其配置为非交互模式。Analysis 不会检出文件或拉取完整历史。无需额外设置 OCR 选项。

启用 `--analysis` 后，在 `ocr viewer` 中用同一个会话 ID 即可打开一份报告，在 **Review** 和 **Analysis** 标签页之间切换。**Analysis** 显示执行状态、分析范围内的变更文件数（不是读取过的文件数）、模型的自评和引用的证据。点击正文中的引用编号可查看对应证据；展开 **Evidence** 可浏览已引用和未引用的取证记录。

展开 **Conversations** 可逐轮查看已记录的 Analysis 请求、模型回复、工具调用及其结果。HTML 导出不包含这份对话记录。分析报告的 Markdown、结果元数据、证据和执行日志保存在 `~/.opencodereview/sessions/<encoded-repo>/<session-id>/analysis/` 下。证据和日志可能包含源码；未完成的分析可能没有最终状态。

OCR 构建版本见 `analysis/result.json` 的 `ocr_version`，或合并报告 JSON 的 `manifest.execution.ocr_version`。`--background` 条目的 `content_hash` 是背景全文的 SHA-256 哈希值。

开启 `OCR_RAW_LOGGING=1` 后，评审和分析的每次 HTTP 尝试都写入 OCR 存储目录下同一个[原始日志文件](../telemetry/) `raw/<encoded-repo>/<session-id>.jsonl`，与分析执行日志分开保存。

### 恢复中断的评审

每次 `ocr review` 都会在 `~/.opencodereview/sessions/` 下保存本地会话日志。
正常完成的文本输出只展示评审结果，不打印 session ID；可使用
`ocr session list/show` 查找已保存会话，或用 `--format json` 在机器可读输出中获取
`session_id`。如果评审被中断，先列出已保存会话，再从与当前评审目标一致的会话恢复：

```bash
ocr session list
ocr session show <session-id>
ocr session comments <session-id>
ocr review --from main --to feature-branch --resume <session-id>
ocr review --commit abc123 --resume <session-id>
ocr review --resume <session-id>   # 工作区（不传模式参数）
```

恢复逻辑是严格的。只有当本次运行评审的对象与父运行完全一致时，checkpoint 才会被复用：

- 工作区评审仅在评审对象未变时才能恢复：基准 commit 与未提交变更都必须一致。
  若父会话的 manifest 记录了 `input.workspace_snapshot`，单独使用 `--resume` 会重新捕获快照，校验选中的补丁后，用这份快照继续 Review；不会重新运行 Analysis，也不会回退到实时读取。
  其他工作区会话在恢复期间仍读取实时文件。这些会话比较的是选中并解析后的 diff，而不是工作区的逐字节快照：未跟踪文件
  增加或删除末尾换行、或仅 LF/CRLF 行尾变化，都会归一化为同一 diff，仍可恢复；
  实质内容修改会改变 diff，恢复会被拒绝
- 评审模式必须一致：区间会话不能以单 commit 模式恢复
- 解析后的输入必须一致。ref 的*写法*不参与比较（`abc1234` 与 `abc1234def`
  指向同一个 commit），但如果相同的 ref 现在解析到不同的 diff，或规则、过滤器
  改变了选中的文件集合，整次恢复会被拒绝，而不是部分复用
- 切换 provider 或 model 必须通过 `--provider` / `--model` 显式声明；经由配置
  文件或环境变量发生的变化一律拒绝
- 父运行必须带有 run manifest，输入正是拿它来校验的。文件派发开始后，Ctrl-C 会
  优雅取消评审并写出 manifest，因此已完成的 checkpoint 仍可恢复；未能优雅关闭的
  进程和早于 run manifest 的老 session 则没有 manifest
- 只有父 manifest 认领过的文件才会复用。manifest 未认领或已损坏的 checkpoint 只
  影响它自己那个文件——该文件重新评审一次，其余不受影响
- `--preview` 和 `--resume` 不能同时使用

被拒绝的恢复不会留下任何产物：不创建 session、不写 manifest、不调用 LLM。

### 输出

#### Text（默认，`--audience human`）

评审运行时流式输出进度行，随后每条评论一个块（带 `path:start-end` 的暗色
Unicode 分隔头、按 100 列折行的评论正文，以及（存在时）建议替换的彩色内联
diff）。运行结束时 stdout 末尾打印一份摘要：

```
[ocr] 17 file(s) changed, reviewing 9 in /path/to/repo
[ocr] Skipping image.png — filtered by path/extension rules
[ocr]   ▶ file_read "src/foo.go"
[ocr]   ✔ file_read (12ms)
[ocr] Plan completed for src/foo.go
…

─── src/foo.go:42-47 ───
Concurrent map access without a lock — wrap with sync.RWMutex.

- m[k] = v
+ mu.Lock(); defer mu.Unlock(); m[k] = v

…
[ocr] Summary: 9 file(s) reviewed, 14 comment(s), ~21344 token(s) used (input: ~18012, output: ~3332), 1m12s elapsed
```

#### Text（agent，`--audience agent`）

评论输出相同，但通过一个内部可静默的 stdout writer 屏蔽进度行
（[`internal/stdout`](https://github.com/alibaba/open-code-review/blob/main/internal/stdout/stdout.go)）。
在 CI / 流水线中交给另一个 agent 时使用。

#### JSON

```bash
ocr review --format json --audience agent
```

JSON 文档始终独占 stdout。在默认的 `--audience human` 下，`[ocr]` 进度行会在评审
过程中实时输出到 **stderr**，因此既能观察长时间运行的进度，又能把 stdout 直接管道
给解析器：

```bash
ocr review --format json > result.json   # 进度仍显示在终端上
ocr review --format json | jq .summary   # stdout 是单个 JSON 文档
```

传入 `--audience agent` 可完全去掉进度行，或用 `2>/dev/null` 在 shell 层丢弃。

```json
{
  "status": "success",
  "llm": {
    "provider": "anthropic",
    "model": "claude-opus-5-5"
  },
  "summary": {
    "files_reviewed": 9,
    "comments": 1,
    "total_tokens": 21344,
    "input_tokens": 18012,
    "output_tokens": 3332,
    "elapsed": "1m12s"
  },
  "comments": [
    {
      "path": "src/foo.go",
      "content": "Concurrent map access without a lock — wrap with sync.RWMutex.",
      "start_line": 42,
      "end_line": 47,
      "existing_code": "m[k] = v",
      "suggestion_code": "mu.Lock(); defer mu.Unlock(); m[k] = v",
      "thinking": "Looking at line 42, the map …"
    }
  ]
}
```

顶层字段：

| 字段         | 说明                                                                                                                                                                                                     |
| ------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `status`     | 输出包含 `manifest` 字段时，为 manifest 的终态：`complete`、`partial`、`failed`、`skipped`；否则为 `success`、`completed_with_warnings`、`completed_with_errors`。`skipped` 也用于没有可评审文件的情况。 |
| `llm`        | 实际解析的 LLM 标识。规范化后的 `model` 始终存在；`provider` 仅在使用已命名的配置 provider 时存在。                                                                                                      |
| `message`    | 可选。人类可读摘要，如 `"No comments generated. Looks good to me."`。                                                                                                                                    |
| `summary`    | 可选。运行聚合：`files_reviewed`、`comments`、`total_tokens`、`input_tokens`、`output_tokens`、`cache_read_tokens`（omitempty）、`cache_write_tokens`（omitempty）、`elapsed`。`skipped` 运行时省略。    |
| `comments`   | 总是存在，可能为空。每条评论的字段如上例。                                                                                                                                                               |
| `warnings`   | 可选。当一个或多个子 agent 失败时存在；每条描述受影响文件与错误。                                                                                                                                        |
| `session_id` | 可选。持久化的评审运行会包含该字段；重试兼容的评审时可传给 `ocr review --resume <session-id>`。                                                                                                          |
| `resume`     | 可选。恢复运行时存在，包含 `resumed_from`、`reused_files`、`rerun_files`、`previous_model` 和 `current_model`。                                                                                          |

当没有文件可评审时，JSON 模式会发一个 `skipped` 外壳，以便调用方区分“无变更”
与“无发现”：

```json
{
  "status": "skipped",
  "message": "No supported files changed.",
  "llm": {
    "provider": "anthropic",
    "model": "claude-opus-5-5"
  },
  "comments": []
}
```

### 退出码

| 码  | 含义                                                                                                   |
| --- | ------------------------------------------------------------------------------------------------------ |
| `0` | 评审完成或跳过（可能零评论或有非致命警告）。仅由已配置预算限制导致的部分评审也以 `0` 退出。            |
| `1` | 致命错误，或 timeout、provider 错误、配置错误等 per-group 操作性失败。CLI 会在返回错误前输出已有结果。 |

警告会内联打印；JSON 模式下会加入 `warnings` 数组。可查看
`manifest.coverage.failed` 了解受影响文件及其失败分类。

## `ocr scan`

无需 Git diff 的全文件扫描。直接从工作树读取每个文件的当前内容交给
LLM 评审——适合审计陌生代码库或没有有意义 diff 的目录。

```text
ocr scan [flags]
ocr s      [flags]   (alias)
```

不传入 `--path` 时，扫描整个仓库。

### 参数

| 参数                    | 简写 | 默认     | 说明                                                                                                                                                                                                                                                                                                                           |
| ----------------------- | ---- | -------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `--path <list>`         | -    | 整个仓库 | 逗号分隔的仓库相对目录或文件（如 `internal/agent`、`internal/llm/client.go`）。选择器按工作树中的实际路径解析：原拼写优先，因此 `src` 不会同时选中同级的 `SRC/`；在不区分大小写的文件系统（Windows、默认 macOS）上，用其他大小写拼写、但文件系统能解析时，仍会选中对应文件；若选择器指向的路径不存在，则报错而不是得到空扫描。 |
| `--exclude <patterns>`  | -    | -        | 逗号分隔的 gitignore 风格排除模式（如 `**/generated/*,*.pb.go`）；与 `rule.json` 的 excludes 合并。                                                                                                                                                                                                                            |
| `--output <path>`       | `-o` | 标准输出 | 将扫描结果写入 UTF-8 文件（`-` 表示标准输出）。首次写入时惰性创建文件，运行失败不会截断已有文件；文本格式自动剥离 ANSI 颜色码。                                                                                                                                                                                                |
| `--preview`             | `-p` | `false`  | 枚举并过滤文件但跳过 LLM。打印文件列表、可评审/排除数量、总行数及每个文件的排除原因。支持 `--format json`；不支持 `--format sarif`。                                                                                                                                                                                           |
| `--resume <session-id>` | -    | -        | 恢复先前的扫描。使用 `ocr session list` 查找会话 ID，并沿用原来的 `--path` 范围。                                                                                                                                                                                                                                              |

```bash
ocr scan --preview                              # 查看会扫描哪些文件
ocr scan --path internal/agent                  # 扫描单个目录
ocr scan --path internal/agent,internal/llm/client.go
ocr scan --exclude '**/generated/*,*.pb.go'
```

完整参数列表见 `ocr scan -h`。

## `ocr session`

列出和查看保存在 `~/.opencodereview/sessions/` 下的本地评审会话日志。
可用它查找 session ID、查看逐文件检查点状态，并恢复中断的区间或单 commit 评审。

```text
ocr session <sub-command>
ocr sessions <sub-command>   (alias)

Sub-commands:
  list, ls        List recent review sessions for the current repo
  show <id>       Show one session's metadata and per-file items
  comments <id>   Show the review comments recorded in one session
```

### `ocr session list`

```bash
ocr session list
ocr session list --limit 50
ocr session list --json
```

| 参数            | 默认     | 说明                                      |
| --------------- | -------- | ----------------------------------------- |
| `--repo <path>` | 当前目录 | 要列出会话的仓库。                        |
| `--json`        | `false`  | 以 JSON 输出会话摘要。                    |
| `--limit <n>`   | `20`     | 限制列出的会话数量。使用 `0` 表示不限制。 |

### `ocr session show`

默认根据 ID 在所有已保存的仓库会话中查找。传入 `--repo .` 可保留原先仅在当前目录
范围内查找会话的行为。

使用默认的全局查找且 ID 唯一时，切换 worktree 或移除原工作目录后仍能查看。
若多个仓库保存了相同的 ID，命令会列出候选仓库，要求用 `--repo` 指定其中一个。
`--repo` 目前要求指定的仓库目录仍然存在；如果要选择的会话所属仓库目录已被删除，
目前就无法通过 `--repo` 选择该会话。

恢复的运行还会打印它所继续的父运行，若这次恢复跨了 provider 或 model，也会打印这次切换。

```bash
ocr session show <session-id>
ocr session show --json <session-id>
ocr session show --repo . <session-id>
ocr session show --repo /path/to/repo <session-id>
```

| 参数            | 默认     | 说明                                       |
| --------------- | -------- | ------------------------------------------ |
| `--repo <path>` | 所有仓库 | 仅在指定的、仍然存在的仓库目录下查找会话。 |
| `--json`        | `false`  | 以 JSON 输出会话元数据和逐文件条目。       |

### `ocr session comments`

输出会话中保存的所有评审评论，渲染风格与 `ocr review` 的终端输出一致
（路径、行范围、严重程度标签、建议 diff）。

```bash
ocr session comments <session-id>
ocr session comments --json <session-id>
ocr session comments --severity high <session-id>
ocr session comments --severity critical,high --category bug,security <session-id>
```

| 参数                | 默认     | 说明                                                                |
| ------------------- | -------- | ------------------------------------------------------------------- |
| `--repo <path>`     | 当前目录 | 要查看会话的仓库。                                                  |
| `--json`            | `false`  | 以 JSON 数组输出评论。                                              |
| `--severity <list>` | 全部     | 逗号分隔的要包含的严重程度（`critical`、`high`、`medium`、`low`）。 |
| `--category <list>` | 全部     | 逗号分隔的要包含的类别（如 `bug`、`security`）。                    |

### `ocr session compare`

将两个会话的问题分为四类：**new**（仅出现在 after 会话）、**persisting**
（两个会话都有）、**resolved**（仅出现在 before 会话）、**not reviewed**
（出现在 before 会话，但 after 会话没有评审该文件，因此不计为已解决）。

匹配依据是文件路径、类别和问题代码片段，而不是行号，所以仅仅是行号发生偏移
的问题仍然算作 persisting。如果 after 会话的运行清单记录了文件重命名，匹配前
会先将旧路径映射到新路径。

```bash
ocr session compare <before-session-id> <after-session-id>
ocr session diff <before-session-id> <after-session-id>
ocr session compare --json <before-session-id> <after-session-id>
```

两个会话必须属于同一个仓库，否则命令报错。评审模式不同只会在 stderr 输出
警告，因此 `--json` 输出仍可直接用于管道。

| 参数            | 默认值   | 说明                                                                      |
| --------------- | -------- | ------------------------------------------------------------------------- |
| `--repo <path>` | 当前目录 | 要对比会话的仓库。                                                        |
| `--json`        | `false`  | 以 JSON 输出对比结果（`new`、`persisting`、`resolved`、`not_reviewed`）。 |

### `ocr session export`

将单个会话渲染为一个自包含的 HTML 文件。查看器的样式表和脚本会被内联，
因此该文件可以通过 `file://` 打开而无需任何网络访问，CI 也可以将评审
结果归档为构建产物。

```bash
ocr session export -o review.html
ocr session export 20250601-100000-abc123 -o review.html
```

不指定会话 id 时，导出该仓库最新的会话。之所以这样默认，是因为
`ocr review` 成功时并不会打印会话 id。不指定 `-o` 时，HTML 输出到标准输出。

导出的页面内嵌了该会话记录的被评审源码片段，因此在发布之前，请像对待
仓库本身一样谨慎处理该文件。

| 参数                    | 默认值   | 说明                             |
| ----------------------- | -------- | -------------------------------- |
| `--repo <path>`         | 当前目录 | 要导出会话的仓库。               |
| `--output <path>`、`-o` | 标准输出 | 将 HTML 写入文件而不是标准输出。 |

### `ocr session rm`

从 `~/.opencodereview/sessions/` 中删除一个已保存的会话。如果会话附有 Analysis 报告，其报告、证据和日志也会一并删除。

```bash
ocr session rm 9f2c1b4a-7e35-4d61-b2f0-6c8a41d9e72b
ocr session rm 9f2c1b4a-7e35-4d61-b2f0-6c8a41d9e72b --yes
ocr session rm 9f2c1b4a-7e35-4d61-b2f0-6c8a41d9e72b --repo ~/work/my-project
```

只要会话 id 就够了，因此在任何目录下都能运行。如果同一个 id 在多个仓库中都存在，
命令会列出候选项并且不删除任何内容；用 `--repo` 指定其中一个。

命令会打印该会话的仓库、分支、开始时间、文件数和评论数，并请你确认。**非交互式的
stdin 一律视为「否」**，因此流水线或 CI 任务需要传入 `--yes`（`-y`）来跳过确认。

元数据无法解析的会话仍然可以删除；完全读不了的会话则会报错而不是删除。使用
`--repo` 时，记录了其他仓库或没有记录仓库的会话会被拒绝：这种情况请只用 id 删除。

| 标志            | 默认值   | 说明                       |
| --------------- | -------- | -------------------------- |
| `--repo <path>` | 所有仓库 | 只在该仓库下查找这个会话。 |
| `--yes`、`-y`   | `false`  | 跳过确认提示。             |

## `ocr memory`

在本地或 CI 运行以下命令，OCR 会从本次评审的基线提交中提取业务知识，再检查当前改动。`DB` 是仓库目录外一个可信 SQLite 数据库的绝对路径。

```bash
ocr review --from main --to HEAD --memory-db "$DB" --memory-sync
```

OCR 会读取相关代码、配置、测试、历史版本和提交说明。添加 `--memory-discussions <URL或文件>` 可以纳入 GitHub PR、GitLab MR 或本地 JSON 导出的评审讨论。在线读取使用本机已登录的 `gh` 或 `glab`。本地文件是一个 JSON 数组，每条讨论包含 `id`、`body`，可附带 `path`、`revision`、`url` 和 RFC3339 格式的 `created_at`、`updated_at`、`expires_at`。

在同一个 GitHub PR 推送新代码后，可以在含有相关提交的本地仓库运行以下命令，把行内回复带入下一轮评审。

```bash
ocr review --from main --to HEAD --memory-db "$DB" --memory-sync --memory-discussions "$PR_URL"
```

OCR 会将回复关联到原评论，并记录 GitHub 提供的回复公开提交时的代码版本。如果下一轮又对这些代码提出意见，OCR 会核对回复中的理由在当前代码上是否成立，再决定撤回意见或删去其中有误的部分。再次运行上面的命令可以读入新回复。只想复用已导入的回复时，用 `--memory-db "$DB" --review-id "$PR_URL"`。同时提供多个讨论来源或只评审上次推送以来的增量时，请明确传入当前 PR 的 `--review-id`。

如果能在 Go、Python 或 JavaScript 函数里定位到原来讨论的操作，而函数的实现改了，OCR 也可以主动回查原意见。它会对照回复时的源码和本次改动，由独立核验确认当时的解释成立、现在的改动确实使原问题出现，再发表意见。

从本地 JSON 导入时，给原评论和回复填写相同的 `review_id` 和 `path`，并为两者分别填写 `published_at`、`published_revision` 和 `updated_at`。原评论还需提供 `original_revision`、改动后代码的 `start_line`、`end_line` 和对应原文 `source_quote`。回复的 `reply_to` 填原评论的 `id`。评审时用 `--review-id` 选择这组讨论。如果导出数据缺少回复时的提交号，仍可用于提取业务知识。

针对整个文件的评论可以只提供其 `path` 和 `original_revision` 作为位置。OCR 会核对 Git 中对应版本的文件，在评审该文件的改动时将这条历史讨论提供给模型。

如果改动位于 Python 模块的顶层函数中，OCR 还会从基线版本里寻找通过相对导入直接调用这个函数的其他模块。例如，订单创建代码可以说明计算结果怎样写入订单。如果仅凭调用处还不能确定实际影响，评审可以在基线和待评审代码中查找字段定义、使用位置或测试。它会核实这次调用和最终结果，再在改动的函数上提出意见。单独运行 `memory sync` 时，可以用 `--at 路径:行号` 指定函数内的一行来查找调用方。

squash 合并会改变提交号。对于改动后代码一侧的行内评论，OCR 会向托管平台核实合并状态，并检查原始代码在合并版本和本次版本中是否都能唯一定位。核验成功后，记录保留原评审提交、源码行、合并提交和时间，历史评审从合并时刻起可以使用这项依据。

也可以在指定版本上单独提取规则，之后让评审任务只读数据库。

```bash
ocr memory sync --ref main --scope src/payments --discussions notes.json --memory-db "$DB"
ocr memory list --search refund --memory-db "$DB"
ocr memory feedback "$RULE_ID" --action confirm --reason "Matches the settlement contract" --memory-db "$DB"
ocr review --from main --to HEAD --memory-db "$DB"
```

`sync` 输出读入的来源、拒绝的记录和采样限制。`--path` 以及 `--at path:line` 可以优先检查指定代码。回放历史评审时，向 `sync --as-of` 和 `review --memory-as-of` 传入当时的时间，讨论需要有可核对的最后编辑时间。

规则保留来源、适用范围和条件。模型提取的规则先标为候选；评审会定位本次改动中的代码，核对调用路径和例外。对明确绑定了 JSON Schema 的 JSON 文件，OCR 还能直接检查字段的 `const`、`enum` 取值。`memory learn` 可以建立这类绑定。`memory decide --review-id <id>` 用于记录某次评审的判断及理由；后续评审使用相同的 `--review-id` 和数据库来复核。

运行 `memory list --ref <commit>` 可查看规则是否仍适用。用 `feedback --action reject` 或 `feedback --action replace --replacement <id>` 附上理由来处理错误或过时的规则，或用 `memory revoke <id>` 撤回一条记录。

主评审读取 diff 时会一起收到相关讨论的原文、先前的纠正和适用规则。Agent 可以检查当前调用方、测试或配置，再决定是否发表意见。它会核对先前纠正的理由是否仍然成立。代码变化使原问题重新出现时，可以再次报告。结构化规则和拟撤回的意见还可以对照当前代码核验。`--no-filter` 保留原有意见。

运行 `ocr review --format json` 后，可在 `manifest.review_decisions` 查看被否决的候选意见、发生阶段和理由。若模型没有给出能归到该候选的具体解释，记录会注明 `reason_source: "unavailable"`。最终发表的意见在 `comments` 中。

`manifest.knowledge_reviews` 按文件组和轮次列出初审实际看到的知识。`partial_ids` 标出证据有省略的记录，`budget_limited` 表示受提示词预算限制。文件组的复核决定附有 `reason_code`。`would_skip` 表示按新策略可跳过，仍按原预算申请复核。`skipped` 表示已跳过该次复核。

Go 或 Python 中的相关代码移到其他行后，OCR 可以重新定位引用。如果免手续费等例外的触发条件变了，旧评审里的解释就会失效。

如果改动修改了基线提交里成立的规则，Agent 可以看到原来的含义和在当前代码中仍能逐字定位的依据，并检查哪些调用方或测试仍依赖原来的行为。首次核验建议撤回一条意见，或同一评审里仍有适用于该文件的人工决定时，另一次独立核验会检查整条意见的触发条件和后果。意见换了说法也会复核，证据不足时保留。

如果重复意见声称某个表达式是这次才引入的，核验可以引用同一处单行替换的前后两行。OCR 会逐字核对旧行、新行和有争议的表达式。仅凭这份差异撤回时，意见必须与原来记录的意见相同。换了说法的意见仍可依据独立的当前来源撤回。

如果导入的评审讨论约定了某个部署采用哪种行为，OCR 会把带日期的原文与这次修改的代码入口对应起来，对同一输入比较约定结果、修改前的结果和修改后的结果。只有能确认约定适用于当前改动，并能同时引用原文和当前实现时，OCR 才会据此新增一条意见。

带日期且关联到仓库文件的讨论会保留原文，即使模型没有从中提炼出规则。约定点名了实现函数时，OCR 可以查找它在当前版本的定义，引用连续几行代码说明实际行为，也可以核对入口实际加载的配置。如果这些依据回答了原评审里“请确认是否采用这个模式”的疑问，独立核验会检查整条意见，再决定是否撤回或以已确认的缺陷替代。如果普通评审已在相同行指出同一个故障，OCR 会逐条比较两份意见，确认重复时保留原意见。

如果一条推断出的意见依赖同一改动文件里的两个函数，OCR 会用报告里的输入核对实际返回或写入的值。例如，要判断开票比例是否出错，需要查到最终计算比例时用的分母。如果无法准确定位这两个完整函数，OCR 会记录警告，保留普通评审的结果。

部署约定有时只点名业务入口，计算却写在另一个文件里。遇到能明确解析的本地导入，OCR 会沿改动的调用和被调用的实现，用同一输入核对改动前后的结果，并在意见里注明约定和实现依据。如果要撤回普通评审意见，还会独立检查原意见的触发条件和实际后果。

## `ocr rules`

规则自查。只有一个子命令：

```text
ocr rules check [flags] <file-path>

Flags:
  --repo <path>    要检查的项目目录（默认：当前目录）。
                   如果该目录位于 Git 工作树中，则从工作树根目录加载规则。
  --rule <path>    Path to a custom rule JSON file
```

对给定文件路径，OCR 会：

1. 遍历四层规则链（custom → project → global → system）。
2. 取第一条匹配。
3. 打印**来源层**、匹配的 **glob 模式**，以及解析出的**规则文本**。

```bash
$ ocr rules check src/main/java/com/example/Foo.java
File: src/main/java/com/example/Foo.java
Source: System built-in
Pattern: **/*.java
Rule:
────────────────────────────────────────
<contents of internal/config/rules/rule_docs/java.md>
────────────────────────────────────────
```

可用于排查“为什么我的自定义规则没触发？”——完整的优先级说明见
[评审规则](../review-rules/)。

## `ocr config`

将 key 持久化到 `~/.opencodereview/config.json`，并提供交互式配置 TUI。四个
子命令：

```text
ocr config set <key> <value>
ocr config unset <key>                     Clear a saved config value
ocr config provider                        Interactive provider setup
ocr config model                           Interactive model selection
```

- **`set`**——非交互式写入单个配置值（如
  `ocr config set effort high`）。
- **`unset`**——清除一个已保存的配置值。支持 `provider`、`max_tokens`、
  `effort`、`custom_providers.<name>` 和 `mcp_servers.<name>`。删除当前启用的
  自定义 provider 时，`provider` 和 `model` 一并被清空（运行
  `ocr config provider` 重新选择）；`ocr config unset effort` 会回到默认的
  `medium` 档位。
- **`provider`**——启动交互式 provider 配置 TUI（无额外参数；非交互式请用
  `ocr config set provider <name>`）。
- **`model`**——启动交互式 model 选择 TUI（无额外参数；非交互式请用
  `ocr config set model <name>`）。

完整的 key 参考、schema 与示例见[配置](../configuration/)。

## `ocr auth`

`ocr auth login`、`status` 和 `logout` 默认使用 Sign in with ChatGPT。仍支持显式指定 `--provider chatgpt`。

`chatgpt` provider 使用公开的 Sign in with ChatGPT 流程。请参阅 [ChatGPT 预览版指南](../chatgpt-preview/)。

```bash
ocr auth login --provider chatgpt
ocr auth login --provider chatgpt --no-browser
ocr auth login --provider chatgpt --enable-plan
ocr auth login --provider chatgpt --new-account
ocr auth status --provider chatgpt
ocr auth select <saved-client-id> --provider chatgpt
ocr auth logout --provider chatgpt --account <saved-client-id>
ocr llm models
```

`ocr auth` 支持 `--provider chatgpt` 和 `--account <client-id>`；`login` 还支持 `--no-browser`、`--new-account` 和 `--enable-plan`。ChatGPT 不支持 `--device`。`--enable-plan` 会针对已保存的注册请求同意，不能与 `--new-account` 同时使用。模型目录按账户显示；即使目录中没有，显式模型也会被接受。此 provider 的 `extra_body` 仅支持 `reasoning`、`text` 和 `prompt_cache_key`。账户管理、权限和限制请参阅 [ChatGPT 预览版指南](../chatgpt-preview/)。

## `ocr llm`

LLM 工具命令。三个子命令：

```text
ocr llm <sub-command>

Sub-commands:
  test         Send a test conversation to the configured LLM model
  providers    List all built-in LLM providers
  models       List current account-specific ChatGPT models
```

### `ocr llm test`

```text
ocr llm test
```

以与 `ocr review` 完全相同的方式解析 LLM 端点，从
[`internal/config/testconnection/task.json`](https://github.com/alibaba/open-code-review/blob/main/internal/config/testconnection/task.json)
发送一条预置 chat 请求，并打印：

```
Source: <which strategy was used>
URL:    <endpoint URL>
Model:  <effective model>
<the model's reply>
✓ Connection test successful
```

非零退出意味着端点未完整配置，或请求失败（网络 / 鉴权 / 模型错误）。错误信息
会指明具体是哪一种。

### `ocr llm providers`

```text
ocr llm providers [--json]
```

以三列表格列出每个内置 LLM provider：

```
Built-in providers:
  NAME        PROTOCOL    BASE URL
  ----        --------    --------
  anthropic   anthropic   https://api.anthropic.com
  …
```

随后是一条提示，可用 `ocr config provider` 交互式配置，或用
`ocr config set provider <name>` 非交互式配置。

| Flag     | 默认值  | 说明                                                   |
| -------- | ------- | ------------------------------------------------------ |
| `--json` | `false` | 以 JSON 数组输出 provider 元数据和模型目录，而非表格。 |

## `ocr viewer`

```text
ocr viewer [flags]

Flags:
  --addr <address>   listen address (default: localhost:5483)
  --open <mode>      when to open the browser: auto, always, never (default: auto)

Examples:
  ocr viewer                     # start and open the browser
  ocr viewer --addr :3000        # bind to all interfaces on port 3000
  ocr viewer --open=never        # just print the URL
  ocr viewer --open=always       # force it when auto declines (piped output, WSL)
```

启动一个内嵌 HTTP 服务器，读取 `~/.opencodereview/sessions/...`，并以浏览器友好的 UI 渲染历史评审会话。见[会话查看器](../viewer/)。

`--open=auto` 在以下情况跳过打开浏览器：stdout 不是终端、设置了
`SSH_CONNECTION` 且没有转发显示环境、或 Linux 上 `DISPLAY` 与 `WAYLAND_DISPLAY`
均为空；跳过的原因会与 URL 一并打印。若 auto 拒绝但其实有可用浏览器，用
`--open=always`。

## `ocr version`

```text
ocr version
ocr --version
ocr -V
```

打印构建时写入的版本信息、短 Git commit（存在时）、平台
（`<GOOS>/<GOARCH>`）、构建日期（存在时），以及 GitHub URL
（`https://github.com/alibaba/open-code-review`）。

## ocr completion

为 `ocr` 生成 shell 补全脚本，以便在 shell 中对命令名、参数和标志进行 Tab 补全。

### Bash

仅当前会话生效：

```bash
source <(ocr completion bash)
```

持久生效（Linux）：

```bash
ocr completion bash > /etc/bash_completion.d/ocr
```

持久生效（macOS）：

```bash
ocr completion bash > $(brew --prefix)/etc/bash_completion.d/ocr
```

### Zsh

如果 shell 补全尚未启用，请先执行一次：

```bash
echo "autoload -U compinit; compinit" >> ~/.zshrc
```

然后持久加载补全：

```bash
ocr completion zsh > "${fpath[1]}/_ocr"
```

需要打开一个新的 shell 才能生效。

### Fish

仅当前会话生效：

```bash
ocr completion fish | source
```

持久生效：

```bash
ocr completion fish > ~/.config/fish/completions/ocr.fish
```

### PowerShell

仅当前会话生效：

```powershell
ocr completion powershell | Out-String | Invoke-Expression
```

持久生效 —— 先生成脚本，再从 PowerShell 配置文件中加载：

```powershell
ocr completion powershell > ocr.ps1
```

然后在 PowerShell 配置文件中添加一行以加载 `ocr.ps1`。

## 提示与注意

- `--audience agent` **并不**隐含 `--format json`。两者控制不同的事——屏蔽 UI
  vs 结构化载荷。需要二者兼得时组合使用。
- `--background` 是提升评审质量最有效的参数之一——从其他 agent 调用时，始终传入
  需求 / PR 描述。
- 某文件 diff 单独超过 `MAX_TOKENS` 的 80%（默认 `200000`）时，会在调用 LLM 前
  被丢弃。这会记录日志但不会使运行失败。
- 当一个文件组既没有单个文件的变更行数达到 `PLAN_MODE_LINE_THRESHOLD`（`50`），
  合计变更行数也没达到 `PLAN_MODE_GROUP_LINE_THRESHOLD`（`100`，仅对多文件组
  生效）时，plan 阶段会被**自动跳过**。

## 另见

- [快速开始](../quickstart/)——安装并完成首次评审。
- [配置](../configuration/)——参数背后的环境变量与 config key。
- [评审规则](../review-rules/)——`--rule` 参数与规则解析。
- [集成](../integrations/agent-skill/)——从 agent 与 CI 调用 `ocr review`。
