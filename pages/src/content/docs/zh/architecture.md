---
title: 系统架构
---

`ocr review` 先固定比较范围，再让模型审查变更。相关文件可以共享一次对话，但每个文件只归一个审查组负责。用 `ocr review --preview` 可以在不调用模型的情况下查看审查范围。

## 整体架构 {#review-pipeline}

```mermaid
---
config:
  flowchart:
    rankSpacing: 24
    padding: 8
---
flowchart TD
    A["Git diff"] --> B["文件过滤与规则匹配"]
    B --> C["并行审查组"]
    C -.-> P["Plan"] --> M["Main"]
    C --> M
    M <--> T["工具"]
    M --> D["验证评论"]
    D --> E["Text / JSON / SARIF"]
```

## 变更获取与文件过滤 {#review-inputs}

| 审查输入 | 新侧 | 旧侧 |
| --- | --- | --- |
| `--from BASE --to HEAD` | 已解析的 HEAD 提交 | 两个端点的共同祖先（merge-base） |
| `--commit COMMIT` | 固定的提交 | 第一个父提交，合并提交也一样 |
| 根提交 | 固定的提交 | 空树 |
| 工作区审查 | 工作区快照 | 初始化时固定的 HEAD，而非其父提交 |
| 首次提交前的工作区 | 工作区快照 | 空树 |

工作区审查以启动时的 HEAD（首次提交前为空树）为旧侧，只捕获一次新侧，包含未被 Git 忽略的未跟踪文件。之后的编辑不会影响补丁、工具读取的内容或评论行号，不需要锁定或监视文件。捕获失败会终止审查；外部 MCP 工具无法保证只读取快照，因此不会启动。审查不需要 HEAD 的父提交，只要 HEAD 可读，浅克隆也可使用。

**过滤顺序决定结果。** `include` 能覆盖默认路径和扩展名过滤，但不能恢复二进制文件、受保护的敏感路径、显式 `exclude` 的文件，也不能找回获取 diff 时已经跳过的目录。删除的文件和超出预算的补丁不会作为审查目标分发。详见[审查规则](../review-rules/)。

过滤后，`selectFiles` 将不含 hunk 的 Git diff 标记为 `unchanged`。文件仍会出现在提示词的变更列表中，供审查其他文件时参考。OCR 将其记为已排除，跳过该文件的成本估算和审查。

## 语义分组与并发调度 {#grouping}

接口和调用方的变更放在一起，才容易看出两端的约定是否一致。但把所有调用方塞进同一条提示词，又会挤占关键代码的空间。OCR 根据路径、源码与测试的配对关系、diff 中的引用来判断哪些文件适合一起审查。

默认情况下，OCR 在本地对 2–3 个文件分组。增删合计不足 200 行时通常合并审查；达到 200 行时，保留强关联文件组，其余文件分别审查。待审查文件至少有 4 个且本地无法确定分组时，`GROUPING_TASK` 最多发送一次请求，提供完整的文件编号列表和可选的变更线索，不发送补丁正文。

即使模型请求失败，本地算法仍会完成分组，并检查每组最多 10 个文件的限制和提示词预算。`--concurrency` 控制同时执行的组数（默认 8），各组的对话相互独立。

每个文件只由一个组负责审查。OCR 还可以根据本地识别出的跨组关联，为每组提供最多两个其他组的文件作为只读上下文。这部分内容不超过 800 个 token，也不超过提示词预算的 10%。补丁过大时只提供路径，不截取部分 diff。预算不足时，规划和主审查阶段都会先移除这部分上下文，再考虑移除审查计划或跳过审查。无论是通过 `code_comment` 提交评论，还是跨文件重定位评论，目标都必须是本组负责的文件。

## Agent 执行循环 {#agent-loop}

1. **Plan** — 默认关闭。启用 `--plan` 后，OCR 根据变更规模决定是否为该组请求一次审查清单。模型只能看到工具说明，不能调用工具。规划失败不影响主审查。
2. **Main** — 模型调用[内置工具](../tools/)收集证据，通过 `code_comment` 提交评论，以 `task_done` 结束当前轮次。
3. **`--effort`** — `low`、`medium`（默认）、`high` 分别最多审查 1、2、3 轮。后续轮次保留已确认的问题，不再沿用原计划。某轮没有新发现时，该组提前结束。

`--max-tools` 限制的是**每轮内**的工具交互次数。任务取消、连续三次交互没有有效结果或预算耗尽都可能使循环提前结束。报告为空时，先检查警告，确认审查是否完整。

## 上下文与 Token 管理 {#token-budgets}

模型需要原始指令和最近的工具结果。OCR 保留初始消息，将较早的交互压缩成摘要，并尽量保留最近的完整对话轮次。以下阈值依据本地估算，不等同于服务商的实际计数。

| 限制 | 行为 |
|---|---|
| `--max-tokens` | 单任务输入上限。输出由 `MAX_COMPLETION_TOKENS` 单独限制。 |
| > 60% | 启动后台压缩。 |
| ≥ 80% | 同步压缩。压缩后仍达到 80% 时停止循环。 |
| `--max-tokens-budget` | 整个审查的输入与输出总量软上限。`0` 取消总量限制，不关闭压缩。 |

## 评论处理与结果输出 {#findings}

Agent 继续审查时，后台任务将 `existing_code` 与 diff 匹配。匹配失败时，OCR 可以让模型重新定位片段；行号为 `0` 表示未能确认位置。后台任务完成后，过滤器对照 diff 剔除能确定为误报的评论。

`--format` 支持文本、JSON 或 SARIF。启用 `--analysis` 后，独立任务并行分析行为与影响（仅文本或 JSON），需单独检查其状态。用[会话查看器](../viewer/)查看 JSONL 会话，或通过[遥测](../telemetry/)追踪各阶段。

<details>
<summary>什么时候可以恢复上次审查？ (<code>--resume</code>)</summary>

恢复时，OCR 会复用已审查文件的结果，只检查剩余文件。除了选中的变更必须相同，OCR 还需要确认以下条件：

- **工作区**：`HEAD` 和审查输入与保存的会话一致。
- **单提交或区间**：比较两端解析出的版本都与保存的会话一致，仅补丁相同还不够。

如果无法验证，请重新发起审查。

</details>

## 核心模块 {#modules}

| 源码 | 职责 |
|---|---|
| [`cmd/opencodereview`](https://github.com/alibaba/open-code-review/tree/main/cmd/opencodereview) | 命令分发与输出 |
| [`internal/diff`](https://github.com/alibaba/open-code-review/tree/main/internal/diff) | Git 比较基线与变更 |
| [`internal/agent`](https://github.com/alibaba/open-code-review/tree/main/internal/agent) | 筛选、分组与调度 |
| [`internal/config/template`](https://github.com/alibaba/open-code-review/tree/main/internal/config/template) | 任务提示词与限制 |
| [`internal/config/rules`](https://github.com/alibaba/open-code-review/tree/main/internal/config/rules) | [审查规则](../review-rules/) |
| [`internal/llmloop`](https://github.com/alibaba/open-code-review/tree/main/internal/llmloop) | 工具循环与上下文压缩 |
| [`internal/tool`](https://github.com/alibaba/open-code-review/tree/main/internal/tool) | [内置工具](../tools/) |
| [`internal/session`](https://github.com/alibaba/open-code-review/tree/main/internal/session) | 会话存储与检查点 |

[参与贡献](../contributing/) · [CLI 参考](../cli-reference/)
