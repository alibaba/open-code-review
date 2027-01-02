---
title: CLI Reference
---

## Command summary {#command-summary}

[Shared options](#shared-options) · [JSON](#json) · [Exit codes](#exit-codes)

| Command | What it does |
| --- | --- |
| [`ocr review`](#ocr-review) | Review Git changes |
| [`ocr scan`](#ocr-scan) | Scan whole files |
| [`ocr session`](#ocr-session) | Inspect, compare, export or delete reviews |
| [`ocr viewer`](#ocr-viewer) | Session Viewer |
| [`ocr rules`](#ocr-rules) | Review Rules |
| [`ocr config`](#ocr-config) | Model Configuration |
| [`ocr auth`](#ocr-auth) | Sign in with ChatGPT preview |
| [`ocr llm`](#ocr-llm) | List providers or test a connection |
| [`ocr delegate`](#ocr-delegate) | Delegation Mode |
| [`ocr completion`](#ocr-completion) | Bash, Zsh, Fish, PowerShell |
| [`ocr version`](#ocr-version) | Print version, commit, platform, build date, and GitHub URL. |

## Global flags {#global-flags}

Use `ocr <command> --help` for installed options. `--color` accepts `auto` (default), `always` or `never`. Auto disables color in pipes and files.

## `ocr review`

`ocr review [flags]` · `ocr r` · [Code Review](../review/) · [Shared options](#shared-options)

Without a revision, OCR reviews a snapshot of staged, unstaged and non-ignored untracked changes. Later edits are not included. Choose either a commit or a range, never both.

| Flag | Default | Description |
| --- | --- | --- |
| `--commit <sha>` `-c` | — | Single commit to review (vs its parent). |
| `--from <ref>` | — | Branch or revision to compare against. |
| `--to <ref>` | `HEAD` | Requires `--from`. Committed changes since the merge base. |
| `--background-file <path>` `-B` | — | Relative to repo root. Overrides `--background`. |
| `--effort <level>` | `medium` | Up to 1, 2 or 3 rounds: `low`, `medium`, `high`. |
| `--plan` | `false` | Allow review planning for this run. OCR may skip planning for groups that do not need it. |
| `--no-filter` | `false` | Skip comment filtering for each subtask. |
| `--analysis` | off | [Behavior and impact report](../review/#analysis) (`text`, `json`) |
| `--analysis-max-tokens-budget <n>` | `0` (unlimited) | Separate soft token limit for Analysis. |

Do not combine `--analysis` with `--preview`, `--resume` or `--format sarif`.

<details>
<summary>Workspace mode (default) · .gitignore · MCP</summary>

Workspace reviews do not start MCP servers. Check preview for `snapshot_size_limit` (new untracked files over 8 MiB). Resolve conflicts before retrying a failed capture. For commits and ranges, the target `.gitignore` filters changes, not all context reads. Use `--exclude` to prevent Analysis from reading a path.

</details>

## `ocr scan`

`ocr scan [flags]` · `ocr s` · [Code Scan](../scan/) · [Shared options](#shared-options)

| Flag | Default | Description |
| --- | --- | --- |
| `--path <list>` | whole repo | Comma-separated paths from the repo root. Missing paths fail. |
| `--batch <strategy>` | `by-language` | `none`, `by-language`, `by-directory` |
| `--no-plan` | `false` | Skip planning per file. |
| `--no-dedup` | `false` | Keep duplicate findings in each batch. |
| `--no-summary` | `false` | Skip the project summary. |

```bash
ocr scan --path src,lib --preview
```

## Shared options (`review`, `scan`) {#shared-options}

### Scope and rules {#modes}

| Flag | Default | Description |
| --- | --- | --- |
| `--repo <path>` | current dir | Git repository root. |
| `--rule <path>` | — | Path to a custom JSON review rule file. Overrides the project-level and global `rule.json`. |
| `--exclude <patterns>` | — | Comma-separated patterns added to `rule.json` exclusions. |
| `--background <text>` `-b` | — | Context for this run. |
| `--preview` `-p` | `false` | List files and exclusions without calling a model. No SARIF. |
| `--resume <session-id>` | — | Resume a compatible run. Not with `--preview`. |

### Model and resource limits {#per-run-llm-selection}

| Flag | Default | Description |
| --- | --- | --- |
| `--provider <name>` | — | Select a configured provider for this run. Names under both `providers` and `custom_providers` are accepted. |
| `--model <name>` | — | Override the model for this run. |
| `--concurrency <n>` | `8` | Maximum number of subtasks reviewed in parallel. |
| `--max-git-procs <n>` | `16` | Concurrent Git processes across Review and Analysis. |
| `--timeout <minutes>` | `15` | Minutes per subtask. Review multiplies by effort rounds. `0` removes this deadline. |
| `--max-tools <n>` | `review` 100 / `scan` 60 | Tool rounds per subtask. `0` uses defaults; `1`–`49` become `50`. |
| `--max-tokens <n>` | `review` 200000 / `scan` 58888 | Input tokens per subtask. `0` uses saved limits or defaults. |
| `--max-tokens-budget <n>` | `0` (unlimited) | Soft limit on total input and output. Results may be partial. |

[Advanced Configuration](../advanced-configuration/)

### Resuming interrupted reviews {#resuming-interrupted-reviews}

Repeat the original scope and inputs (including `--path` for scans). If selected changes differ, start a new run. To change providers or models on resume, pass `--provider` or `--model` explicitly.

```bash
ocr session list
ocr review --from main --resume <session-id>
```

## Output {#output}

| Flag | Default | Description |
| --- | --- | --- |
| `--format <fmt>` `-f` | `text` | `text`, `json`, `sarif` (SARIF 2.1.0) |
| `--audience <who>` | `human` | `human` shows progress (stderr for JSON/SARIF); `agent` hides it without changing the format. |
| `--output <path>` `-o` | stdout | UTF-8 file without ANSI colors. `-` selects stdout. |

### JSON {#json}

```bash
ocr review --format json --audience agent -o review.json
```

The final report is one JSON object. An empty `comments` array is not proof of coverage. Check `status` and `summary.files_reviewed`. Fields such as `summary` or `manifest` may be absent, especially for skipped runs. Preview has its own format.

| Field | Notes |
| --- | --- |
| `status` | `complete`, `partial`, `failed`, `skipped`. Without a manifest: `success`, `completed_with_warnings`, `completed_with_errors`. |
| `comments[]` | `path`, `start_line`, `end_line`, `content` · optional: `severity`, `category`, `existing_code`, `suggestion_code` |
| `summary` | `files_reviewed`, `comments`, `input_tokens`, `output_tokens`, `total_tokens`, `cache_read_tokens`, `cache_write_tokens`, `elapsed`, `budget_exceeded` |
| `manifest.coverage` | `selected`, `completed`, `reused`, `failed`, `excluded`, `waived` |
| `tool_calls` | `total`, `by_tool`, `failure`, `failure_by_tool`, `failure_details` |
| `session_id`, `resume` | `--resume <session-id>` · `resumed_from`, `reused_files`, `rerun_files`, `previous_model`, `current_model` |
| `llm`, `trace_id` | `llm.model`, `llm.provider` · OpenTelemetry |
| `groups`, `project_summary` | Review groups and optional scan summary. |
| `message`, `warnings`, `retry_report` | Summary, incomplete work and retries. |
| `analysis`, `analysis_meta` | `--analysis` → `schema_version`, `review_status`, `analysis` (Markdown), `analysis_raw`, `analysis_meta.execution_status`, `analysis_meta.usage`, `analysis_meta.elapsed` |

### Exit codes (`ocr review`) {#exit-codes}

| Code | Meaning |
| --- | --- |
| `0` | Completed (even with findings), skipped, or partial solely due to the token budget. |
| `1` | Failed, or incomplete due to a timeout, provider or configuration error. Partial results may still be available. |

For strict CI, require `status: complete` and `tool_calls.failure_by_tool.code_comment` equal to zero or absent. Check finding severity separately. Analysis failures do not change the review exit code.

## `ocr session`

| Command | Alias | What it does |
| --- | --- | --- |
| [`ocr session list`](#ocr-session-list) | `ocr sessions list`, `ocr session ls` | List saved review sessions. |
| [`ocr session show <id>`](#ocr-session-show) | `ocr sessions show <id>` | Inspect one session and its per-file checkpoints. |
| [`ocr session comments <id>`](#ocr-session-comments) | `ocr sessions comments <id>` | Print the review comments recorded in one session. |
| [`ocr session compare <before> <after>`](#ocr-session-compare) | `ocr session diff <before> <after>` | Compare two sessions' findings: new, persisting, resolved, not reviewed. |
| [`ocr session export [id]`](#ocr-session-export) | — | Export one session as a self-contained HTML file. |
| [`ocr session rm <id>`](#ocr-session-rm) | `ocr session delete <id>`, `ocr session remove <id>` | Delete one saved review session. |

### `ocr session list`

```bash
ocr session list --branch main --limit 5
```

| Flag | Default | Description |
| --- | --- | --- |
| `--repo <path>` | current dir | Repository whose sessions should be listed. |
| `--json` | `false` | Emit session summaries as JSON. |
| `--limit <n>` | `20` | Cap the number of listed sessions. Use `0` for unlimited. |
| `--branch <name>` | — | Exact branch name, case-sensitive. Filter before `--limit`. |

### `ocr session show`

```bash
ocr session show <id> --json
```

| Flag | Default | Description |
| --- | --- | --- |
| `--repo <path>` | all repositories | Restrict the session lookup to this existing repository directory. |
| `--json` | `false` | Emit session metadata and per-file items as JSON. |

### `ocr session comments`

```bash
ocr session comments <id> --severity critical,high
```

| Flag | Default | Description |
| --- | --- | --- |
| `--repo <path>` | current dir | Repository whose session should be inspected. |
| `--json` | `false` | Emit the comments as a JSON array. |
| `--severity <list>` | all | Comma-separated severities to include (`critical`, `high`, `medium`, `low`). |
| `--category <list>` | all | Comma-separated categories to include (e.g. `bug`, `security`). |

### `ocr session compare`

```bash
ocr session compare <before> <after> --json
```

Compare sessions from one repository. A missing finding counts as `not_reviewed`, not `resolved`, if the later run did not check the file.

| Flag | Default | Description |
| --- | --- | --- |
| `--repo <path>` | current dir | Repository whose sessions should be compared. |
| `--json` | `false` | Emit the comparison as JSON (`new`, `persisting`, `resolved`, `not_reviewed`). |

### `ocr session export`

```bash
ocr session export -o review.html
```

Omit the ID to export the latest session. The offline HTML can contain source code. Check it before sharing.

| Flag | Default | Description |
| --- | --- | --- |
| `--repo <path>` | current dir | Repository whose session should be exported. |
| `--output <path>`, `-o` | stdout | Write the HTML to a file instead of stdout. |

### `ocr session rm`

Deletes the saved session and attached Analysis data. Use `--repo` for ambiguous IDs. Non-interactive stdin cancels deletion unless you pass `--yes` (`-y`).

| Flag | Default | Description |
| --- | --- | --- |
| `--repo <path>` | every repository | Only look for the session under this repository. |
| `--yes`, `-y` | `false` | Skip the confirmation prompt. |

`ocr session rm 9f2c1b4a-7e35-4d61-b2f0-6c8a41d9e72b --yes`

## `ocr rules`

Show which rule applies to a given file path and where it came from. [Review Rules](../review-rules/)

```text
ocr rules check [--repo <path>] [--rule <path>] <file>
```

## `ocr config`

[Model Configuration](../configuration/) · [Advanced Configuration](../advanced-configuration/)

| Command | What it does |
| --- | --- |
| `ocr config set <key> <value>` | Persist a config value to `~/.opencodereview/config.json`. |
| `ocr config unset <key>` | Clear a saved key or delete a custom provider or MCP server. |
| `ocr config provider` | Interactive provider-setup TUI. |
| `ocr config model` | Interactive model-selection TUI. |

For `providers.<name>.models` and `custom_providers.<name>.models`, pass a
JSON array of strings (`'["model-a","model-b"]'`) or an unquoted list
(`'model-a,model-b'` or `'[model-a,model-b]'`). Malformed quoted arrays and
lists with an opening bracket but no closing bracket are rejected before
the saved configuration is changed.

## `ocr auth`

[Sign in with ChatGPT preview](../chatgpt-preview/)

```text
ocr auth login [--no-browser] [--new-account | --enable-plan] [--account <id>]
ocr auth status [--account <id>]
ocr auth select <saved-client-id>
ocr auth logout [--account <id>]
```

Default: `--provider chatgpt`. `--no-browser` prints a local URL. `--enable-plan` requests consent for a saved account. No device flow.

## `ocr llm`

| Command | What it does |
| --- | --- |
| `ocr llm test` | Send a small chat request to verify the configured endpoint. |
| `ocr llm providers [--json]` | List all built-in LLM providers. |
| `ocr llm models` | List models for the active ChatGPT account. |

## `ocr delegate` {#ocr-delegate}

[Delegation Mode](../integrations/delegate/) · `ocr d` · `--format text` / `--format json`

```bash
ocr delegate preview --from main
ocr delegate rule --from main src/app.ts
```

## `ocr viewer`

[Session Viewer](../viewer/)

`ocr v` · `--addr localhost:5483` · `--open auto`

```text
ocr viewer [--addr <host:port>] [--open auto|always|never]
```

## `ocr version`

`ocr version` · `ocr --version` · `ocr -V`

## `ocr completion` {#ocr-completion}

Load completions in the current shell:

**Bash**

```bash
source <(ocr completion bash)
```

**Zsh**

```zsh
autoload -Uz compinit && compinit
source <(ocr completion zsh)
```

**Fish**

```fish
ocr completion fish | source
```

**PowerShell**

```powershell
ocr completion powershell | Out-String | Invoke-Expression
```

## Tips & gotchas {#tips-gotchas}

Use `--background` for short requirements or `--background-file` for longer ones. For CI, read JSON from stdout and keep stderr for diagnostics.

[Reviewing against requirements](../reviewing-requirements/) · [CI/CD](../integrations/ci/) · [FAQ](../faq/)
