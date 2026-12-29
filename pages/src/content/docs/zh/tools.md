---
title: 内置工具
---

Review 和 Scan 的 Agent 在主循环中调用以下工具。Plan 阶段不能调用工具，Review 的规划提示词仅引用工具说明。

## 工具概览 {#tool-overview}

| 工具 | 用途 | Review | Scan |
|---|---|:---:|:---:|
| [`file_read`](#fileread) | 读取文件内容 | ✓ | ✓ |
| [`file_read_diff`](#filereaddiff) | 查看文件变更 | ✓ | — |
| [`file_find`](#filefind) | 按名称查找文件 | ✓ | ✓ |
| [`code_search`](#codesearch) | 搜索代码 | ✓ | ✓ |
| [`code_comment`](#codecomment) | 提交审查评论 | ✓ | ✓ |
| [`task_done`](#taskdone) | 结束本轮任务 | ✓ | ✓ |

`--analysis` 启动独立的分析任务，通过 `context_read` 读取已捕获的证据，用 `submit_analysis` 提交影响报告。

[工具定义](https://github.com/alibaba/open-code-review/blob/main/internal/config/toolsconfig/tools.json) · [MCP 服务器](../mcp/)

## `file_read`

按行号读取文件，不接受目录。结果截断时，`IS_TRUNCATED` 为 `true`。若触发 500 行或 256 KiB 的上限，可从 `LINE_RANGE` 结束行的下一行继续读取。单行最多显示 2,048 字节，缩小行号范围也无法读到该行被截断的部分。

| 参数 | 类型 | 默认值 | 说明 |
|---|---|---|---|
| `file_path` | string | 必填 | 仓库相对路径。 |
| `start_line` | integer | `1` | 起始行，从 1 计数。 |
| `end_line` | integer | EOF | 结束行，含该行。 |
| `side` | string | `new` | [仅限 Review](#comparison-sides)，可选 `new` 或 `old`。 |

<details>
<summary>调用示例: file_read</summary>

```json
{
  "name": "file_read",
  "input": {"file_path": "src/cart.go", "start_line": 10, "end_line": 12}
}
```

```text
File: src/cart.go (Total lines: 24)
IS_TRUNCATED: false
LINE_RANGE: 10-12
10|func first(items []Item) Item {
11|    return items[0]
12|}
```

</details>

## `file_read_diff`

读取本次变更中指定文件的补丁。若部分路径未命中，先返回已找到的 diff，再列出缺失路径。每行保留 diff 前缀和最多 2,048 字节正文，截断部分仍可能包含变更。

| 参数 | 类型 | 默认值 | 说明 |
|---|---|---|---|
| `path_array` | string[] | 必填 | 一个或多个变更文件路径。 |

<details>
<summary>调用示例: file_read_diff</summary>

```json
{
  "name": "file_read_diff",
  "input": {"path_array": ["src/cart.go", "src/cart_test.go"]}
}
```

</details>

## `file_find`

先匹配文件名，没有命中时再匹配完整的仓库相对路径。最多返回 100 条路径。

| 参数 | 类型 | 默认值 | 说明 |
|---|---|---|---|
| `query_name` | string | 必填 | 子串，不是 glob。 |
| `case_sensitive` | boolean | `false` | 区分大小写。 |
| `side` | string | `new` | [仅限 Review](#comparison-sides)，可选 `new` 或 `old`。 |

<details>
<summary>调用示例: file_find</summary>

```json
{
  "name": "file_find",
  "input": {"query_name": "src/cart"}
}
```

</details>

## `code_search`

使用 `git grep` 搜索文件内容。所有文件合计最多返回 100 个匹配行，每行最多展示 512 字节。缩小 `file_patterns` 范围可查看更多结果。

| 参数 | 类型 | 默认值 | 说明 |
|---|---|---|---|
| `search_text` | string | 必填 | 不能为空白。字面量限单行、最多 256 个 UTF-8 字节。 |
| `file_patterns` | string[] | 全部文件 | Git pathspec |
| `case_sensitive` | boolean | `false` | 区分大小写。 |
| `use_perl_regexp` | boolean | `false` | 启用 PCRE 正则表达式。 |
| `side` | string | `new` | [仅限 Review](#comparison-sides)，可选 `new` 或 `old`。 |

<details>
<summary>调用示例: code_search · Git pathspec</summary>

```json
{
  "name": "code_search",
  "input": {
    "search_text": "first(",
    "file_patterns": ["*.go", ":(exclude)vendor/"]
  }
}
```

| 目标                  | `file_patterns`                                                    |
| --------------------- | ------------------------------------------------------------------ |
| 单个文件              | `["src/main.go"]`                                                  |
| 所有 Go 文件          | `["*.go"]`                                                         |
| 除测试外所有 Go       | `["*.go", ":(exclude)*_test.go"]`                                  |
| 仅一个目录            | `["src/api/"]`                                                     |
| 多种类型，排除 vendor | `["*.go", "*.ts", ":(exclude)vendor/", ":(exclude)node_modules/"]` |

</details>

## `code_comment`

通过 `comments` 对象数组批量提交评论。下表列出每条评论的字段。读取其他文件作为上下文并不会将其变为审查目标。

| 参数 | 类型 | 默认值 | 说明 |
|---|---|---|---|
| `path` | string | 必填 | 本组负责的目标文件路径。 |
| `content` | string | 必填 | 触发条件和影响。 |
| `existing_code` | string | 必填 | 用于定位评论的原始代码。Review 只复制 diff 中连续的新增行；Scan 直接复制当前文件中的代码。 |
| `category` | string | 必填 | `bug`, `security`, `performance`, `maintainability`, `test`, `style`, `documentation`, `other` |
| `severity` | string | 必填 | `critical`, `high`, `medium`, `low` |
| `suggestion_code` | string | — | 可选替换代码，不会自动应用。 |

<details>
<summary>调用示例: code_comment</summary>

```json
{
  "name": "code_comment",
  "input": {
    "comments": [
      {
        "path": "src/cart.go",
        "content": "An empty cart causes an index-out-of-range panic.",
        "existing_code": "return items[0]",
        "category": "bug",
        "severity": "high"
      }
    ]
  }
}
```

</details>

## `task_done`

结束当前工具调用循环，不会终止整个审查。

| 参数 | 类型 | 默认值 | 说明 |
|---|---|---|---|
| `state` | string | 必填 | 完成时传 `DONE`，无法完成时传 `FAILED`。 |

<details>
<summary>调用示例: task_done</summary>

```json
{"name": "task_done", "input": {"state": "DONE"}}
```

</details>

## 比较侧 {#comparison-sides}

`file_read`、`file_find` 和 `code_search` 使用与 diff 相同的[固定版本](../architecture/#review-inputs)。只有 Review 接受 `side`，Scan 会拒绝该参数。

| `side` | 版本 | 适用场景 |
|---|---|---|
| `new` | 变更后（默认） | 新路径和新行号 |
| `old` | 变更前 | 已删除文件和重命名前的路径 |

## 工具执行与错误 {#execution}

路径不存在时，工具不会自动切到另一侧查找。路径错误或参数无效会返回错误，模型可修正后重试。搜索无匹配不是错误。`code_comment` 先将评论送入[验证流程](../architecture/#findings)，调用成功不代表最终报告一定包含这条评论。

## 扩展能力 {#extending-ocr}

内置工具随 OCR 一同发布，运行时不能禁用或修改，也不能用同名 MCP 工具替换。

| 需求 | 推荐方式 |
|---|---|
| 自定义项目审查规范 | [审查规则](../review-rules/) |
| 补充本次审查的背景信息 | `--background`，`ocr review` 也支持 `--background-file` |
| 接入知识库或外部系统 | [MCP 服务器](../mcp/) · 仅限单提交和区间审查 |
| 新增或修改内置工具 | [参与贡献](../contributing/) · 修改源码，重新构建并运行测试和基准评测。 |
