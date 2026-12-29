---
title: Built-in Tools
---

The Review and Scan agents call these tools during their main loop. Plan cannot call tools: Review only includes tool descriptions in the planning prompt.

## Tool overview {#tool-overview}

| Tool | Purpose | Review | Scan |
|---|---|:---:|:---:|
| [`file_read`](#fileread) | Read lines from a file | ✓ | ✓ |
| [`file_read_diff`](#filereaddiff) | Inspect patches | ✓ | — |
| [`file_find`](#filefind) | Find files by name | ✓ | ✓ |
| [`code_search`](#codesearch) | Search file contents | ✓ | ✓ |
| [`code_comment`](#codecomment) | Report findings | ✓ | ✓ |
| [`task_done`](#taskdone) | End the loop | ✓ | ✓ |

`--analysis` runs a separate task that uses `context_read` for captured evidence and `submit_analysis` for its impact report.

[Tool definitions](https://github.com/alibaba/open-code-review/blob/main/internal/config/toolsconfig/tools.json) · [MCP Servers](../mcp/)

## `file_read`

Read numbered lines from a file, not a directory. When `IS_TRUNCATED` is `true` because of the 500-line or 256 KiB limit, resume after the last line in `LINE_RANGE`. The 2,048-byte limit per line also sets `IS_TRUNCATED`, but narrowing the range cannot recover the omitted part of a line.

| Parameter | Type | Default | Description |
|---|---|---|---|
| `file_path` | string | Required | Path relative to the repository root. |
| `start_line` | integer | `1` | First line, counting from 1. |
| `end_line` | integer | EOF | Last line, inclusive. |
| `side` | string | `new` | [Review only](#comparison-sides): `new` or `old`. |

<details>
<summary>Example: file_read</summary>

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

Read patches for files in the same change set. Missing paths are reported after successful results. Long lines retain the diff prefix and up to 2,048 bytes of text; identical prefixes may hide a change.

| Parameter | Type | Default | Description |
|---|---|---|---|
| `path_array` | string[] | Required | One or more changed paths. |

<details>
<summary>Example: file_read_diff</summary>

```json
{
  "name": "file_read_diff",
  "input": {"path_array": ["src/cart.go", "src/cart_test.go"]}
}
```

</details>

## `file_find`

Find up to 100 paths. If no filename matches, search the full repository-relative paths.

| Parameter | Type | Default | Description |
|---|---|---|---|
| `query_name` | string | Required | Substring, not a glob. |
| `case_sensitive` | boolean | `false` | Match case. |
| `side` | string | `new` | [Review only](#comparison-sides): `new` or `old`. |

<details>
<summary>Example: file_find</summary>

```json
{
  "name": "file_find",
  "input": {"query_name": "src/cart"}
}
```

</details>

## `code_search`

Search file contents with `git grep`. Results include up to 100 matching lines across all files, with excerpts of at most 512 bytes per line. Narrow `file_patterns` to see more.

| Parameter | Type | Default | Description |
|---|---|---|---|
| `search_text` | string | Required | Nonblank. Literal queries: one line, up to 256 UTF-8 bytes. |
| `file_patterns` | string[] | All files | Git pathspec |
| `case_sensitive` | boolean | `false` | Match case. |
| `use_perl_regexp` | boolean | `false` | Use PCRE instead of literal text. |
| `side` | string | `new` | [Review only](#comparison-sides): `new` or `old`. |

<details>
<summary>Example: code_search · Git pathspec</summary>

```json
{
  "name": "code_search",
  "input": {
    "search_text": "first(",
    "file_patterns": ["*.go", ":(exclude)vendor/"]
  }
}
```

| Goal                      | `file_patterns`                                                    |
| ------------------------- | ------------------------------------------------------------------ |
| Single file               | `["src/main.go"]`                                                  |
| All Go files              | `["*.go"]`                                                         |
| All Go except tests       | `["*.go", ":(exclude)*_test.go"]`                                  |
| Only one directory        | `["src/api/"]`                                                     |
| Multiple types, no vendor | `["*.go", "*.ts", ":(exclude)vendor/", ":(exclude)node_modules/"]` |

</details>

## `code_comment`

Submit one or more findings in `comments` (an array of objects). Each object follows the schema below. Reading a file for context does not make it a review target.

| Parameter | Type | Default | Description |
|---|---|---|---|
| `path` | string | Required | Target file in this group. |
| `content` | string | Required | Describe the trigger and impact. |
| `existing_code` | string | Required | Copy the exact lines that anchor the comment. Review: consecutive added lines from the diff only. Scan: lines from the file being scanned. |
| `category` | string | Required | `bug`, `security`, `performance`, `maintainability`, `test`, `style`, `documentation`, `other` |
| `severity` | string | Required | `critical`, `high`, `medium`, `low` |
| `suggestion_code` | string | — | Optional replacement, not applied automatically. |

<details>
<summary>Example: code_comment</summary>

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

End the current tool loop, not the entire review.

| Parameter | Type | Default | Description |
|---|---|---|---|
| `state` | string | Required | `DONE` on completion, `FAILED` if the task cannot be completed. |

<details>
<summary>Example: task_done</summary>

```json
{"name": "task_done", "input": {"state": "DONE"}}
```

</details>

## Comparison sides {#comparison-sides}

`file_read`, `file_find` and `code_search` share the [fixed versions](../architecture/#review-inputs) used for the diff. Only Review accepts `side`. Scan rejects it.

| `side` | Version | Use for |
|---|---|---|
| `new` | After (default) | New paths and line numbers |
| `old` | Before | Deleted files and paths before a rename |

## Execution and errors {#execution}

Tools never switch sides to find a missing file. A missing path or invalid argument returns an error to the model, which can correct the request. An empty search result is not an error. `code_comment` queues work for [validation](../architecture/#findings); a successful call does not guarantee a published finding.

## Extending OCR {#extending-ocr}

Built-in tools ship with OCR. You cannot disable or redefine them at runtime. MCP tools cannot replace them.

| Goal | How to do it |
|---|---|
| Set project-wide review guidelines | [Review Rules](../review-rules/) |
| Provide context for one run | `--background` or, for `ocr review`, `--background-file` |
| Connect a knowledge base or external service | [MCP Servers](../mcp/) · Commit and range reviews only |
| Add or change a built-in tool | [Contributing](../contributing/) · Edit the source, rebuild and run tests and benchmarks. |
