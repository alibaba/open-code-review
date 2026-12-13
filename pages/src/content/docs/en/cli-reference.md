---
title: CLI Reference
sidebar:
  order: 6
---

The complete reference for every `ocr` subcommand, flag, and exit
behaviour.

## Global usage

```text
OpenCodeReview - AI-Powered Code Review CLI

Usage:
  ocr [command]

Commands:
  review, r    Start a code review
  rules        Inspect and debug review rules
  memory       Manage versioned repository evidence for review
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

## Global flags

Available on every command, and accepted either before or after the subcommand
(`ocr --color=never review` and `ocr review --color=never` are equivalent).

| Flag                            | Default | What it does                                                                                                                                                                         |
| ------------------------------- | ------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `--color <auto\|always\|never>` | `auto`  | When to emit ANSI color. `auto` colorizes only when stdout is a terminal, so piping or redirecting yields plain text. `always` keeps color through a pipe (useful for `\| less -R`). |

Text output is plain whenever stdout is not a terminal, so it can be piped
safely:

```bash
ocr review --commit HEAD | gh issue comment 123 --body-file -
```

`TERM=dumb` also disables color.

## Command summary

| Command                                    | Alias                                                | What it does                                                                  |
| ------------------------------------------ | ---------------------------------------------------- | ----------------------------------------------------------------------------- |
| `ocr review`                               | `ocr r`                                              | Run a code review and emit comments.                                          |
| `ocr memory`                               | —                                                    | Discover repository knowledge, inspect citations, and maintain review decisions.|
| `ocr scan`                                 | `ocr s`                                              | Scan complete files without requiring a Git diff.                             |
| `ocr rules check <file>`                   | —                                                    | Show which rule applies to a given file path and where it came from.          |
| `ocr config set <key> <value>`             | —                                                    | Persist a config value to `~/.opencodereview/config.json`.                    |
| `ocr config unset custom_providers.<name>` | —                                                    | Delete a custom provider (clears active `provider`/`model` if it was active). |
| `ocr config provider`                      | —                                                    | Interactive provider-setup TUI.                                               |
| `ocr config model`                         | —                                                    | Interactive model-selection TUI.                                              |
| `ocr llm test`                             | —                                                    | Send a small chat request to verify the configured endpoint.                  |
| `ocr llm providers`                        | —                                                    | List all built-in LLM providers.                                              |
| `ocr session list`                         | `ocr sessions list`, `ocr session ls`                | List saved review sessions.                                                   |
| `ocr session show <id>`                    | `ocr sessions show <id>`                             | Inspect one session and its per-file checkpoints.                             |
| `ocr session comments <id>`                | `ocr sessions comments <id>`                         | Print the review comments recorded in one session.                            |
| `ocr session compare <before> <after>`     | `ocr session diff <before> <after>`                  | Compare two sessions' findings: new, persisting, resolved, not reviewed.      |
| `ocr session export [id]`                  | —                                                    | Export one session as a self-contained HTML file.                             |
| `ocr session rm <id>`                      | `ocr session delete <id>`, `ocr session remove <id>` | Delete one saved review session.                                              |
| `ocr viewer`                               | —                                                    | Launch the local web UI for past review sessions (`localhost:5483`).          |
| `ocr version`                              | —                                                    | Print version, commit, platform, build date, and GitHub URL.                  |

`ocr` and `ocr -h` print top-level usage. Each subcommand also accepts
`-h` / `--help`.

## `ocr review`

The main command. Resolves a Git diff, groups the changed files
semantically, dispatches one sub-agent per group, collects review
comments, and prints them. Final `review` and `scan` reports list findings
from least to most severe in text, JSON, and SARIF: `low`, `medium`, `high`,
then `critical`. Findings whose reported severity is missing or unrecognized
come before `low`. Ties keep their collection order, which can vary between
parallel runs.

### Synopsis

```text
ocr review [flags]
ocr r      [flags]   (alias)
```

If no flags are passed, OCR runs in **workspace mode** — review of all
staged + unstaged + untracked changes in the current directory's repo.

### Flags

| Flag                               | Short | Default                    | Description                                                                                                                                                                                                                                                                                                                                                                                                                              |
| ---------------------------------- | ----- | -------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--repo <path>`                    | —     | current dir                | Git repository root.                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `--from <ref>`                     | —     | —                          | Source ref to start the diff from (e.g., `main`).                                                                                                                                                                                                                                                                                                                                                                                        |
| `--to <ref>`                       | —     | —                          | Target ref to end the diff at (e.g., `feature-branch`). When set, OCR computes `merge-base(from, to)..to`. When `--from` is set and `--to` is omitted, it defaults to `HEAD` (committed changes only, like `git diff <from>...HEAD`).                                                                                                                                                                                                    |
| `--commit <sha>`                   | `-c`  | —                          | Single commit to review (vs its parent).                                                                                                                                                                                                                                                                                                                                                                                                 |
| `--preview`                        | `-p`  | `false`                    | Run the filter pipeline but skip the LLM. Prints the file list and exclusion reasons. Honors `--format json`; `--format sarif` is not supported (a preview has no completed findings to emit).                                                                                                                                                                                                                                           |
| `--no-filter`                      | —     | `false`                    | Keep all review comments and skip the per-subtask `REVIEW_FILTER_TASK` LLM post-processing call. A subtask reviews a single file or a bundle of related files.                                                                                                                                                                                                                                                                           |
| `--resume <session-id>`            | —     | —                          | Resume from a previous compatible range, commit, or workspace review session.                                                                                                                                                                                                                                                                                                                                                            |
| `--format <fmt>`                   | `-f`  | `text`                     | `text` (human-readable), `json` (machine-readable comment array), or `sarif` (SARIF 2.1.0 report for GitHub Code Scanning).                                                                                                                                                                                                                                                                                                              |
| `--output <path>`                  | `-o`  | stdout                     | Write review results to a UTF-8 file (`-` means stdout). Lazily created on first write so failed runs leave existing files untouched. Text format automatically strips ANSI color codes.                                                                                                                                                                                                                                                 |
| `--audience <who>`                 | —     | `human`                    | `human` streams progress lines (to stderr when `--format` is `json`/`sarif`, so stdout stays a single parseable document); `agent` suppresses progress entirely and prints only the final summary / JSON.                                                                                                                                                                                                                                |
| `--background <text>`              | `-b`  | —                          | Optional requirement / business context injected into the plan + main prompts.                                                                                                                                                                                                                                                                                                                                                           |
| `--background-file <path>`         | `-B`  | —                          | Path to a Markdown file used as review background. Takes precedence over `--background` when both are set.                                                                                                                                                                                                                                                                                                                               |
| `--exclude <patterns>`             | —     | —                          | Comma-separated gitignore-style patterns to exclude; merged with the `excludes` section of `rule.json`                                                                                                                                                                                                                                                                                                                                   |
| `--concurrency <n>`                | —     | `8`                        | Maximum number of subtasks reviewed in parallel.                                                                                                                                                                                                                                                                                                                                                                                         |
| `--timeout <minutes>`              | —     | `15`                       | Per-subtask budget, including LLM calls, tools, and retry waits. `0` disables the task deadline, not request timeouts. Independent request timeout: `OCR_LLM_TIMEOUT` or provider `timeout_sec`, in seconds (default `300`). Scaled linearly by the number of effort review rounds (e.g. 15/30/45 min for low/medium/high).                                                                                                              |
| `--effort <level>`                 | —     | `medium`                   | Review effort preset: `low` (1 review round), `medium` (2 rounds), `high` (3 rounds). More rounds improve recall at proportionally higher cost. Overrides the saved `effort` setting for this run.                                                                                                                                                                                                                                       |
| `--rule <path>`                    | —     | —                          | Path to a custom JSON review rule file. Overrides the project-level and global `rule.json`.                                                                                                                                                                                                                                                                                                                                              |
| `--max-tools <n>`                  | —     | template default           | Max tool-call rounds per subtask. `0` uses the template default (`100`); values 1–49 are clamped up to `50`. A resolved positive value sets the cap exactly.                                                                                                                                                                                                                                                                             |
| `--max-tokens <n>`                 | —     | config or template default | Prompt (input) token ceiling per subtask in both Review and Analysis; the template default is `200000`. Overrides the saved `max_tokens` setting for this run. Does not change the output cap — see `MAX_COMPLETION_TOKENS`.                                                                                                                                                                                                             |
| `--analysis`                       | —     | off                        | Run Behavior/Impact analysis alongside a fresh workspace, commit, or range review (text or JSON only). In workspace mode both tasks use one private snapshot; later edits are not included. External MCP tools are not started for a snapshot because their reads cannot be pinned. If capture fails, Review continues on the live workspace and Analysis reports a diagnostic. Not compatible with preview or resume. Analysis has 300 investigation rounds, independent of `--max-tools`, plus at most one submission-only round if the budget is exhausted. A failed or skipped analysis does not change the Review exit status. |
| `--analysis-max-tokens-budget <n>` | —     | `0` (unlimited)            | Set a soft limit on total input and output tokens for Analysis only. One additional model request can run concurrently with Review. Inspect `analysis_meta.usage` and `analysis_meta.execution_status` in JSON.                                                                                                                                                                                                                          |
| `--max-tokens-budget <n>`          | —     | `0` (unlimited)            | Cap total input + output token usage for the review. Checked before every LLM round: a subtask already over budget gets one final round to submit findings and is reported as `failed(budget)`, no further subtasks are dispatched, and the CLI emits available results.                                                                                                                                                                 |
| `--provider <name>`                | —     | —                          | Select a configured provider for this run. Names under both `providers` and `custom_providers` are accepted.                                                                                                                                                                                                                                                                                                                             |
| `--model <name>`                   | —     | —                          | Override the resolved LLM model for this run (e.g., `claude-opus-5-5`).                                                                                                                                                                                                                                                                                                                                                                  |
| `--max-git-procs <n>`              | —     | `16`                       | Maximum number of concurrent Git subprocesses across Review and Analysis combined.                                                                                                                                                                                                                                                                                                                                                       |

> Mode flags are mutually exclusive: pass either `--from`/`--to`, or
> `--commit`, or neither (workspace mode). Mixing them is a hard error.
> Workspace analysis captures tracked files and non-ignored untracked files without changing your index, refs, or object store. Index states that cannot be captured faithfully (such as unresolved merges, skip-worktree entries, or submodules), unsupported Git view overrides, and oversized untracked files fall back to standalone Review with an Analysis diagnostic.

Project rules and the files they reference are read from the same snapshot as the code. If a loaded project rule cannot be reproduced there (for example, its file is Git-ignored), the same fallback applies rather than silently dropping the rule. Global rules and explicit `--rule` inputs are loaded once at startup.

> `--resume` works with range, commit, and workspace reviews and cannot be
> combined with `--preview`.

Use `--memory-db <path>` to consult a knowledge database and `--memory-sync` to refresh it from the comparison base before review. Add `--review-id <id>` for feedback specific to this PR, MR or local review. See [review memory](#ocr-memory).

### Per-run LLM selection

Both `review` and `scan` accept `--provider` and `--model`. The overrides
apply only to the current invocation and do not modify saved configuration:

```bash
ocr review --provider anthropic --model claude-opus-5-5 --format json
ocr scan --provider openai-responses --model gpt-6.2-sol --format json
```

An explicit `--provider` selects a saved entry from `providers` or
`custom_providers` before normal source resolution. Without `--provider`, OCR
preserves the legacy source order: saved configuration, complete `OCR_LLM_*`
environment configuration, complete Claude Code environment configuration, then
shell rc files. `--model` overrides the model within whichever source wins; it
does not change that source order. Incomplete strategies fall through without
being mixed. A selected built-in provider's credentials may still come from its
supported environment variable.

For built-in providers, `--model` accepts IDs outside the suggested models in
`ocr config model`. If the ID is absent from both the built-in list and
`providers.<name>.models`, OCR warns on stderr and leaves validation to the
provider. Custom providers retain their existing `--model` validation rules.

### Modes

#### Workspace mode (default)

```bash
ocr review
```

OCR assembles the working-tree changes from two git commands:

- tracked changes via `git diff HEAD` (staged + unstaged combined against
  `HEAD`; if that comes back empty, OCR falls back to `git diff --staged`)
- untracked files via `git ls-files --others --exclude-standard`, read
  from disk and treated as full-file additions

This is what you usually want pre-commit. Stage selectively if you want
narrower scope.

#### Range mode

```bash
ocr review --from main --to feature-branch
```

OCR computes `merge-base(main, feature-branch)..feature-branch` so you only
see the diff _introduced by_ the feature branch — not unrelated changes
that landed on `main` since branching.

#### Commit mode

```bash
ocr review --commit abc123
ocr review -c abc123
```

Reviews the diff produced by `git show abc123` (i.e., the changes that
single commit introduced).

Commit and range reviews omit changed paths matched by the root `.gitignore`
in the target commit (`--commit` or the resolved `--to`), not the working tree.
Analysis uses the same rule for its change list. An ignored file can still be
read as context; use `--exclude` to prevent Analysis from reading it.

In a partial clone, Analysis reads local objects first. If a required blob is
missing, Git fetches it from the configured promisor remote, subject to Git's
lazy-fetch and transport restrictions. This also applies when Analysis reads
unchanged files for context. Analysis disables Git's own credential prompts.
If you use a custom SSH command or credential helper, configure it to run
without prompting. Analysis does not check out files or fetch the full history.
No additional OCR option is needed.

With `--analysis`, one session ID opens a single report with Review and Analysis
tabs in `ocr viewer`. The Analysis tab shows the investigation's execution status,
changed files in scope (not files read), model assessment, and cited evidence.
Select a numbered reference in the text to read its evidence, or expand
**Evidence** to browse both cited and uncited observations.
Expand **Conversations** to inspect each recorded Analysis request, its model
response, and tool calls and results. This trace stays out of HTML exports.
Its Markdown, result metadata, evidence, and execution trace live under
`~/.opencodereview/sessions/<encoded-repo>/<session-id>/analysis/`. Evidence and
logs can contain source text. An unfinished run may have no final status.

The OCR build version is `ocr_version` in `analysis/result.json` and
`manifest.execution.ocr_version` in the combined review JSON. For `--background`,
`content_hash` is the SHA-256 hash of the full text.

With `OCR_RAW_LOGGING=1`, Review and Analysis HTTP attempts share one
[raw capture](../telemetry/) at `raw/<encoded-repo>/<session-id>.jsonl` under
the OCR storage directory, separate from the Analysis execution trace.

### Resuming interrupted reviews

Every `ocr review` run persists a local session log under
`~/.opencodereview/sessions/`. Successful text output stays focused on review
results and does not print the session ID; use `ocr session list/show` to find
saved sessions, or `--format json` to include `session_id` in machine-readable
output. If a review is interrupted, list saved sessions and resume from one that
matches the same review target:

```bash
ocr session list
ocr session show <session-id>
ocr session comments <session-id>
ocr review --from main --to feature-branch --resume <session-id>
ocr review --commit abc123 --resume <session-id>
ocr review --resume <session-id>   # workspace (no mode flags)
```

Resume is strict by design. Checkpoints are only reused when the resumed run
would review the same thing the parent did:

- a workspace review resumes only when the worktree it reviews is unchanged:
  the base commit and the uncommitted changes must both match. Unlike range or
  commit reviews there is no user commit to pin. If the parent's manifest records
  `input.workspace_snapshot`, plain `--resume` captures a fresh snapshot, checks
  its selected patches, and reuses that snapshot for Review only. It does not
  rerun Analysis or fall back to live reads. Other workspace sessions keep using
  live reads during resume. For these sessions identity is computed from the selected, parsed diff, not
  from a byte-for-byte snapshot of the worktree: adding or removing an untracked
  file's final newline, or an LF/CRLF-only line-ending change, normalizes to the
  same diff and still resumes; a substantive content edit changes the diff and
  is rejected
- the review mode must match: a range session cannot be resumed as a commit one
- the resolved input must match. Ref _spellings_ are not compared — `abc1234`
  and `abc1234def` name the same commit — but if the same refs now resolve to a
  different diff, or the rules or filters changed the selected file set, the
  whole resume is rejected rather than partially reused
- a provider or model change must be asked for explicitly with `--provider` /
  `--model`. A change that arrived through config or the environment is rejected
- the parent must carry a run manifest, which is what its input is verified
  against. After file dispatch begins, Ctrl-C cancels the review gracefully and
  records one, so completed checkpoints remain resumable. A process killed
  before graceful shutdown and sessions older than run manifests do not have one
- only files the parent's manifest settled are reused. A checkpoint the manifest
  does not account for, or one that is unreadable, costs that file its
  checkpoint and nothing more — it is simply reviewed again
- `--preview` and `--resume` cannot be used together

A rejected resume writes nothing: no session, no manifest, no LLM call.

### Output

#### Text (default, `--audience human`)

Progress lines stream as the review runs, followed by one block per
comment (a dim Unicode-rule header with `path:start-end`, the comment
body wrapped to 100 columns, and — when present — a colored inline diff
of the suggested replacement). A run summary lands on stdout at the end:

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

#### Text (agent, `--audience agent`)

Identical comment output, but progress lines are suppressed via an internal
quiet-able stdout writer ([`internal/stdout`](https://github.com/alibaba/open-code-review/blob/main/internal/stdout/stdout.go)).
Use this in CI / when piping into another agent.

#### JSON

```bash
ocr review --format json --audience agent
```

The document is always written to stdout on its own. With the default
`--audience human` the `[ocr]` progress lines stream to **stderr** as the review
runs, so you can watch a long run and still pipe stdout straight into a parser:

```bash
ocr review --format json > result.json   # progress still visible on the terminal
ocr review --format json | jq .summary   # stdout is a single JSON document
```

Pass `--audience agent` to drop the progress lines altogether, or `2>/dev/null`
to discard them at the shell.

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

Top-level fields:

| Field        | Notes                                                                                                                                                                                                                                           |
| ------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `status`     | When the output includes a `manifest` field, its terminal state: `complete`, `partial`, `failed`, or `skipped`. Otherwise: `success`, `completed_with_warnings`, or `completed_with_errors`. `skipped` also covers the no-supported-files case. |
| `llm`        | Resolved LLM identity. The normalized `model` is always present; `provider` is present only for a named configured provider.                                                                                                                    |
| `message`    | Optional. Human-readable summary, e.g. `"No comments generated. Looks good to me."`.                                                                                                                                                            |
| `summary`    | Optional. Run aggregates: `files_reviewed`, `comments`, `total_tokens`, `input_tokens`, `output_tokens`, `cache_read_tokens` (omitempty), `cache_write_tokens` (omitempty), `elapsed`. Omitted for `skipped` runs.                              |
| `comments`   | Always present, possibly empty. Per-comment fields are the ones in the example above.                                                                                                                                                           |
| `warnings`   | Optional. Present when one or more sub-agents failed; each entry describes the affected file and the error.                                                                                                                                     |
| `session_id` | Optional. Present on persisted review runs; pass this to `ocr review --resume <session-id>` when retrying compatible reviews.                                                                                                                   |
| `resume`     | Optional. Present on resumed runs with `resumed_from`, `reused_files`, `rerun_files`, `previous_model`, and `current_model`.                                                                                                                    |

When no files were eligible for review, JSON mode emits a `skipped`
envelope instead so callers can distinguish "no changes" from "no findings":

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

### Exit codes

| Code | Meaning                                                                                                                                                               |
| ---- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `0`  | Review completed or was skipped (possibly with zero comments or non-fatal warnings). A partial review caused only by configured budget limits also exits `0`.         |
| `1`  | Fatal error, or an operational per-group failure such as a timeout, provider error, or bad configuration. The CLI emits available results before returning the error. |

Warnings are printed inline; in JSON mode they're added to the `warnings`
array. Inspect `manifest.coverage.failed` for the affected files and their
failure classifications.

## `ocr scan`

Full-file review without a Git diff. Each file's current content is read
from the working tree and sent to the LLM — useful for auditing an
unfamiliar codebase or a directory with no meaningful diff.

```text
ocr scan [flags]
ocr s      [flags]   (alias)
```

With no `--path`, the whole repository is scanned.

### Flags

| Flag                    | Short | Default    | Description                                                                                                                                                                                                                                                                                                                                                                                                         |
| ----------------------- | ----- | ---------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--path <list>`         | -     | whole repo | Comma-separated repo-relative directories or files to scan (e.g., `internal/agent`, `internal/llm/client.go`). Selectors resolve against the working tree: the spelled path wins over a case-variant sibling, a differently-cased spelling that the filesystem resolves (Windows, default macOS) still selects the tracked files, and a selector that names no existing path is an error rather than an empty scan. |
| `--exclude <patterns>`  | -     | -          | Comma-separated gitignore-style patterns to skip (e.g., `**/generated/*,*.pb.go`); merged with `rule.json` excludes.                                                                                                                                                                                                                                                                                                |
| `--output <path>`       | `-o`  | stdout     | Write scan results to a UTF-8 file (`-` means stdout). Lazily created on first write so failed runs leave existing files untouched. Text format automatically strips ANSI color codes.                                                                                                                                                                                                                              |
| `--preview`             | `-p`  | `false`    | Enumerate and filter files without calling the LLM. Prints the file list, reviewable/excluded counts, total lines, and per-file exclusion reasons. Honors `--format json`; `--format sarif` is not supported.                                                                                                                                                                                                       |
| `--resume <session-id>` | -     | -          | Resume a previous scan. Use `ocr session list` to find the session ID and repeat the original `--path` scope.                                                                                                                                                                                                                                                                                                       |

```bash
ocr scan --preview                              # see what would be scanned
ocr scan --path internal/agent                  # scan one directory
ocr scan --path internal/agent,internal/llm/client.go
ocr scan --exclude '**/generated/*,*.pb.go'
```

See `ocr scan -h` for the full flag list.

## `ocr session`

Lists and inspects local review session logs saved under
`~/.opencodereview/sessions/`. Use it to find a session ID, inspect
per-file checkpoint status, and resume interrupted reviews.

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
ocr session list --branch feat/my-feature --limit 5
ocr sessions ls --repo /path/to/repo --branch main --json
```

| Flag              | Default     | Description                                                                 |
| ----------------- | ----------- | --------------------------------------------------------------------------- |
| `--repo <path>`   | current dir | Repository whose sessions should be listed.                                 |
| `--json`          | `false`     | Emit session summaries as JSON.                                             |
| `--limit <n>`     | `20`        | Cap the number of listed sessions. Use `0` for unlimited.                   |
| `--branch <name>` | empty       | Only list sessions whose saved branch name matches exactly, including case. |

Branch filtering runs before `--limit` and preserves newest-first ordering.
Omitting `--branch` or passing an empty value keeps the unfiltered behavior.
When filtering, sessions without a recorded branch are excluded; no matches
produce a branch-specific message in text mode or `[]` in JSON mode.

The filter uses saved session metadata, so a deleted branch remains searchable
without checking out that branch. The repository directory selected by `--repo`
must still exist, but it need not remain a Git checkout. Filtering does not change
the checks required to resume a session.

### `ocr session show`

Finds the session by id across saved repositories by default. Pass `--repo .`
to retain the previous current-directory-scoped lookup.

With the default global lookup, a unique id remains inspectable after switching
worktrees or removing the original checkout. If the id exists under multiple
repositories, the command lists them and requires `--repo` to select one.
`--repo` currently requires an existing repository directory, so it cannot select
an ambiguous session whose original checkout has been removed.

A resumed run also prints the run it continued, and the provider/model
transition when the resume crossed one.

```bash
ocr session show <session-id>
ocr session show --json <session-id>
ocr session show --repo . <session-id>
ocr session show --repo /path/to/repo <session-id>
```

| Flag            | Default          | Description                                                        |
| --------------- | ---------------- | ------------------------------------------------------------------ |
| `--repo <path>` | all repositories | Restrict the session lookup to this existing repository directory. |
| `--json`        | `false`          | Emit session metadata and per-file items as JSON.                  |

### `ocr session comments`

Prints every review comment persisted in a session, rendered in the same
style as `ocr review` terminal output (path, line range, severity badge,
suggestion diff).

```bash
ocr session comments <session-id>
ocr session comments --json <session-id>
ocr session comments --severity high <session-id>
ocr session comments --severity critical,high --category bug,security <session-id>
```

| Flag                | Default     | Description                                                                  |
| ------------------- | ----------- | ---------------------------------------------------------------------------- |
| `--repo <path>`     | current dir | Repository whose session should be inspected.                                |
| `--json`            | `false`     | Emit the comments as a JSON array.                                           |
| `--severity <list>` | all         | Comma-separated severities to include (`critical`, `high`, `medium`, `low`). |
| `--category <list>` | all         | Comma-separated categories to include (e.g. `bug`, `security`).              |

### `ocr session compare`

Groups the findings of two sessions into four buckets: **new** (only in the
after session), **persisting** (in both), **resolved** (only in the before
session) and **not reviewed** (in the before session, in files the after
session never looked at, so they are not counted as resolved).

Findings are matched on path, category and the offending snippet, not on line
numbers, so a finding that only moved down the file still counts as
persisting. When the after session's manifest records a file rename, the old
path is mapped to the new path before matching.

```bash
ocr session compare <before-session-id> <after-session-id>
ocr session diff <before-session-id> <after-session-id>
ocr session compare --json <before-session-id> <after-session-id>
```

Both sessions must belong to the same repository; otherwise the command
fails. Different review modes only print a warning on stderr, so `--json`
output stays pipeable.

| Flag            | Default     | Description                                                                    |
| --------------- | ----------- | ------------------------------------------------------------------------------ |
| `--repo <path>` | current dir | Repository whose sessions should be compared.                                  |
| `--json`        | `false`     | Emit the comparison as JSON (`new`, `persisting`, `resolved`, `not_reviewed`). |

### `ocr session export`

Renders one session as a single self-contained HTML file. The viewer's
stylesheet and script are inlined, so the artifact opens over `file://` with no
network access at all and CI can archive a review as a build artifact.

```bash
ocr session export -o review.html
ocr session export 20250601-100000-abc123 -o review.html
```

With no session id the newest session for the repository is exported. That is
the default because a _successful_ `ocr review` never prints its session id.
Without `-o` the HTML goes to stdout.

The exported page embeds the reviewed source excerpts the session recorded, so
treat the file with the same care as the repository itself before publishing it.

| Flag                    | Default     | Description                                  |
| ----------------------- | ----------- | -------------------------------------------- |
| `--repo <path>`         | current dir | Repository whose session should be exported. |
| `--output <path>`, `-o` | stdout      | Write the HTML to a file instead of stdout.  |

### `ocr session rm`

Deletes one persisted session from `~/.opencodereview/sessions/`, including its
attached Analysis report, evidence and logs if present.

```bash
ocr session rm 9f2c1b4a-7e35-4d61-b2f0-6c8a41d9e72b
ocr session rm 9f2c1b4a-7e35-4d61-b2f0-6c8a41d9e72b --yes
ocr session rm 9f2c1b4a-7e35-4d61-b2f0-6c8a41d9e72b --repo ~/work/my-project
```

The id is enough on its own, so the command runs from any directory. If the same
id is saved for more than one repository, the candidates are listed and nothing
is deleted; pass `--repo` to pick one.

The session's repository, branch, start time, file count and comment count are
printed, and you are asked to confirm. **A non-interactive stdin answers no**, so
a pipeline or a CI job must pass `--yes` (`-y`) to skip the prompt.

A session whose metadata cannot be parsed is still deletable; one that cannot be
read at all is reported instead. With `--repo`, a session that records a
different repository, or none, is refused: delete it by id alone.

| Flag            | Default          | Description                                      |
| --------------- | ---------------- | ------------------------------------------------ |
| `--repo <path>` | every repository | Only look for the session under this repository. |
| `--yes`, `-y`   | `false`          | Skip the confirmation prompt.                    |

## `ocr memory`

Use a trusted SQLite database outside the checkout. Set `DB` to its absolute path. To learn what the accepted codebase says and check a proposed change in a local checkout or CI, run:

```bash
ocr review --from main --to HEAD --memory-db "$DB" --memory-sync
```

OCR samples committed code, configuration, nearby tests, commit messages and earlier file versions at the comparison base. Changed paths and hunk locations help it find relevant code. The proposed implementation is reviewed against that knowledge. Add `--memory-discussions <url-or-file>` to ingest review feedback. GitHub pull requests and GitLab merge requests use the signed-in `gh` or `glab` CLI for a repository remote. Other workflows can supply a JSON array of objects with a stable `id`, a `body`, and optional `path`, `revision`, `url`, `created_at`, `updated_at` and `expires_at`. Use RFC3339 timestamps.

To use inline replies when reviewing the next push to a GitHub PR, run this from a checkout containing both revisions:

```bash
ocr review --from main --to HEAD --memory-db "$DB" --memory-sync --memory-discussions "$PR_URL"
```

OCR links a reply to the original inline comment and records the commit on which GitHub says the reply was submitted. When a later finding concerns those lines, OCR checks the explanation against the current code before withdrawing or editing the finding. Import new replies with the same command. To reuse imported replies without fetching them again, pass `--memory-db "$DB" --review-id "$PR_URL"`. Set the review ID explicitly when supplying multiple discussion sources or reviewing just the changes since a previous push.

When OCR can locate the same operation in a Go, Python or JavaScript function, a change to that function can also prompt it to revisit the original concern without a new draft finding. It compares the code at submission with the current patch and independently verifies that the earlier explanation held then and the changed implementation makes the concern actionable now.

For a local JSON export, give the parent and reply the same `review_id` and `path`, with `published_at`, `published_revision` and `updated_at` for each note. Include the parent's `original_revision`, right-side `start_line`, `end_line` and exact `source_quote`. Set the reply's `reply_to` to the parent's `id` and use `--review-id` with that export's review ID. Ordinary discussion exports remain usable as source material when the submission commit is unknown.

For a comment about a file as a whole, supply its `path` and `original_revision`. OCR checks that file in Git and can show the discussion as file-level history when reviewing a change to it.

When a changed line belongs to a top-level Python function, OCR can also follow a relative import from another module in the comparison base to find a direct call. The caller shows how the application uses the result, for example when writing an order. If the caller leaves an effect unclear, review can look up a field, consumer or test in the base and reviewed code. It rechecks the call and its observable result before adding a finding in the changed function. Standalone discovery can use the same caller search with `--at path:line`.

After a squash merge, OCR can recover a right-side inline comment when the hosting service confirms the merge and the quoted lines identify one location in both the landed file and the selected revision. The record keeps the original review revision, source lines, merge revision and merge time. Historical reviews use this evidence from the merge time onward.

To curate a database separately, run discovery on a chosen commit and provide the resulting database read-only to review jobs:

```bash
ocr memory sync --ref main --scope src/payments --memory-db "$DB" \
  --discussions review-notes.json
ocr memory list --search refund --memory-db "$DB"
ocr memory feedback "$RULE_ID" --action confirm --reason "Matches the settlement contract" --memory-db "$DB"
ocr review --from main --to HEAD --memory-db "$DB"
```

`sync` uses the configured model. `--provider` and `--model` override it. Discovery ties each proposed rule, its scope and conditions to quoted source lines. It reports admitted sources, rejected records and sampling limits. Use `--path` or `--at path:line` to prioritize specific evidence. For historical replay, pass the review-time cutoff to `sync --as-of` and `review --memory-as-of`. A historical cutoff requires a known last-edit time for discussion text. An unchanged extraction input can reuse its database receipt.

### Explicit constraints and decisions

```bash
ocr memory learn contracts/payment.json --scope src/payments --memory-db "$DB"
ocr memory decide src/api/charge.go --evidence-lines 18-22 --scope src/payments/charge.go \
  --review-id PR-43 --finding "Multiply the input by 100" \
  --reason "The incoming value is already in cents" --memory-db "$DB"
ocr memory list --review-id PR-43 --search cents --memory-db "$DB"
ocr review --from main --to HEAD --review-id PR-43 --memory-db "$DB"
ocr memory revoke "$MEMORY_ID" --memory-db "$DB"
```

For a JSON Schema containing `{"properties":{"unit":{"const":"cents"}}}`,
`learn` extracts the assertion and records the source commit, path and
property. It also supports direct property `enum` arrays of scalars.
Use `--property` to select one property and `--ref` to read a committed
revision (default `HEAD`). The supplied scope is the file or directory
governed by the schema. A decision can cite any repository evidence file, such
as the caller, a regression test or the contract. Supply the exact reviewed
file as its scope, the review identifier, the finding and the reason. Only
record text suitable for the configured review model.

### How review uses knowledge

`list --ref <commit>` shows the state of each record. A schema constraint can be `verified`. Model-extracted rules start as `candidate`. Human confirmation and matching evidence can establish a `current` rule. A PR-local rationale is `historical` and requires a fresh check against the changed code. Records can also be changed, unavailable, conflicting, expired, rejected or superseded. A shallow checkout needs the cited commits and ancestry. Use `feedback --action reject` or `feedback --action replace --replacement <id>` with a reason to correct the knowledge. A time-limited PR decision accepts `decide --expires-at <RFC3339>`.

Each review group retrieves records using paths and identifiers from its diff. For a JSON document explicitly mapped to a schema, OCR checks present property values against current `const` and `enum` constraints. When a schema changes, the reviewer also sees the previous and proposed property constraints so it can check affected consumers.

If a code change edits a rule that held at the comparison base, the reviewer sees its previous meaning and the exact source lines still present in the reviewed version. This helps it trace a caller or test that depends on the old behavior. A separate assessment checks a finding's full trigger and effect when a withdrawal is proposed or a previous decision still applies to its file and review ID. Reworded findings receive the same check. An inconclusive assessment keeps the finding.

The ordinary review receives relevant discussion text, earlier corrections and applicable rules alongside the diff. The agent can inspect a caller, test or configuration file before reporting a finding. It checks whether a previous correction still explains the current behavior. A change that invalidates the explanation can bring the finding back. Structured rules and proposed withdrawals can receive further checks against the current code. `--no-filter` retains the original findings.

With `ocr review --format json`, inspect `manifest.review_decisions` for rejected candidates. Each entry identifies the stage, candidate and reason. A model decision without an attributable explanation has `reason_source: "unavailable"`. The final comments are in `comments`.

In `manifest.knowledge_reviews`, each numbered round lists the records shown to the reviewer. `partial_ids` identifies shortened evidence and `budget_limited` flags a prompt limit. The group decision includes a `reason_code`. With `would_skip`, OCR still requests a check under the usual budget. With `skipped`, OCR omits that check.

Prior dismissals remain scoped to their review ID. A moved citation can remain applicable in Go and Python. Changing the cited guard or losing its supporting evidence withdraws the old rationale.

For a repeated finding about an inherited expression, the assessor can cite both sides of a one-line replacement. OCR checks the exact old line, the reported line and the disputed expression. Using only this diff evidence requires the same recorded finding. A reworded finding can be refuted with independently cited current evidence.

When an imported review discussion identifies which behavior a deployment uses, OCR checks the original dated decision against the affected entry point. It compares the expected result with the old and new results for the same input. OCR adds a finding based on the agreement only when it can establish that the agreement applies and cite both the decision and the current implementation.

A dated discussion attached to a repository file remains available even when the extractor derives no rule from it. The reviewer can follow an implementation named by the agreement to its current definition and cite several consecutive lines when a single line omits part of the behavior. It can also check which setting the entry point loads from the current configuration. When that evidence answers a tentative comment, an independent assessment checks the entire original comment before withdrawing it or replacing it with a confirmed finding. If an ordinary finding already diagnoses the same failure on the same lines, OCR checks both findings and keeps the original.

An inferred finding can connect two functions in the same edited file. OCR checks which value the code actually returns or stores for the reported input before adding the finding. For example, a change in an intermediate amount only affects a billing percentage if that amount participates in its calculation. If either function cannot be located unambiguously, OCR records a warning and keeps the ordinary review.

A deployment agreement may name an entry point while a separate file implements the calculation. If a changed call resolves to a supported local import, OCR can trace the same input through the caller, the imported code and the patch. The report cites the agreement and the implementation record. Before withdrawing an ordinary finding, OCR checks its stated condition and observable outcome.

Revocation applies to subsequent runs, including imports of the same
assertion at another commit. Changed effective evidence invalidates review
resume. Storage is scoped by the normalized origin remote, or by the local
Git common directory for repositories without a network origin.

## `ocr rules`

Rule introspection. There is exactly one subcommand:

```text
ocr rules check [flags] <file-path>

Flags:
  --repo <path>    Project directory to inspect (default: current directory).
                   Inside a Git worktree, rules are loaded from the worktree root.
  --rule <path>    Path to a custom rule JSON file
```

For the given file path, OCR:

1. Walks the four-layer rule chain (custom → project → global → system).
2. Picks the first match.
3. Prints the **source layer**, the **glob pattern** that matched, and the
   resolved **rule text**.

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

Useful for debugging "why isn't my custom rule firing?" — see
[Review Rules](../review-rules/) for the full priority story.

## `ocr config`

Persists keys to `~/.opencodereview/config.json` and offers interactive
setup TUIs. Four subcommands:

```text
ocr config set <key> <value>
ocr config unset <key>                     Clear a saved key
ocr config provider                        Interactive provider setup
ocr config model                           Interactive model selection
```

- **`set`** — write a single config value non-interactively. `effort`
  accepts `low` / `medium` / `high` and sets the default review effort for
  every run; `--effort` overrides it per invocation.
- **`unset`** — clear a saved key. `provider`, `max_tokens`, `effort`,
  `custom_providers.<name>`, and `mcp_servers.<name>` are supported.
  Clearing `effort` restores the default `medium` preset. If a deleted
  provider was the active one, `provider` and `model` are cleared (run
  `ocr config provider` to pick a new one).
- **`provider`** — launch the interactive provider-setup TUI (no extra
  arguments; use `ocr config set provider <name>` for non-interactive
  setup).
- **`model`** — launch the interactive model-selection TUI (no extra
  arguments; use `ocr config set model <name>` for non-interactive
  setup).

See [Configuration](../configuration/) for the full key reference,
schemas, and examples.

## `ocr auth`

Sign in with ChatGPT is the default for `ocr auth login`, `status` and `logout`. Explicit `--provider chatgpt` remains supported.

Use the documented Sign in with ChatGPT flow with the `chatgpt` provider. See the [ChatGPT preview guide](../chatgpt-preview/).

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

`ocr auth` accepts `--provider chatgpt` and `--account <client-id>`; `login` also accepts `--no-browser`, `--new-account` and `--enable-plan`. ChatGPT does not support `--device`. `--enable-plan` requests consent for a saved registration and cannot be combined with `--new-account`. The model list is account-specific; an explicit model is accepted even if the list omits it. This provider accepts `extra_body` only for `reasoning`, `text` and `prompt_cache_key`. See the [ChatGPT preview guide](../chatgpt-preview/) for account handling, permissions and restrictions.

## `ocr llm`

LLM utility commands. Three subcommands:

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

Resolves the LLM endpoint exactly the way `ocr review` does, sends a single
canned chat request from
[`internal/config/testconnection/task.json`](https://github.com/alibaba/open-code-review/blob/main/internal/config/testconnection/task.json),
and prints:

```
Source: <which strategy was used>
URL:    <endpoint URL>
Model:  <effective model>
<the model's reply>
✓ Connection test successful
```

A non-zero exit means either the endpoint isn't fully configured or the
request failed (network / auth / model error). The error message tells you
which.

### `ocr llm providers`

```text
ocr llm providers [--json]
```

Lists every built-in LLM provider in a three-column table:

```
Built-in providers:
  NAME        PROTOCOL    BASE URL
  ----        --------    --------
  anthropic   anthropic   https://api.anthropic.com
  …
```

Followed by a hint to configure one interactively with `ocr config
provider` or non-interactively with `ocr config set provider <name>`.

| Flag     | Default | Description                                                                     |
| -------- | ------- | ------------------------------------------------------------------------------- |
| `--json` | `false` | Emit provider metadata and model catalogs as a JSON array instead of the table. |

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

Starts an embedded HTTP server that reads
`~/.opencodereview/sessions/...` and renders past review sessions in a
browser-friendly UI. See [Session Viewer](../viewer/).

`--open=auto` skips the browser when stdout is not a terminal, when
`SSH_CONNECTION` is set with no display forwarded, or when Linux has neither
`DISPLAY` nor `WAYLAND_DISPLAY`; the reason is printed alongside the URL. Use
`--open=always` where auto declines but a browser is in fact reachable.

## `ocr version`

```text
ocr version
ocr --version
ocr -V
```

Prints the version stamped at build time, the short Git commit (when
present), the platform (`<GOOS>/<GOARCH>`), the build date (when present),
and the GitHub URL (`https://github.com/alibaba/open-code-review`).

## ocr completion

Generate shell completion scripts for `ocr`, so command names, flags,
and arguments can be tab-completed in your shell.

### Bash

One-shot, current session only:

```bash
source <(ocr completion bash)
```

Persistent (Linux):

```bash
ocr completion bash > /etc/bash_completion.d/ocr
```

Persistent (macOS):

```bash
ocr completion bash > $(brew --prefix)/etc/bash_completion.d/ocr
```

### Zsh

If shell completion isn't already enabled in your environment, enable
it once:

```bash
echo "autoload -U compinit; compinit" >> ~/.zshrc
```

Then load completions persistently:

```bash
ocr completion zsh > "${fpath[1]}/_ocr"
```

Start a new shell for this to take effect.

### Fish

One-shot, current session only:

```bash
ocr completion fish | source
```

Persistent:

```bash
ocr completion fish > ~/.config/fish/completions/ocr.fish
```

### PowerShell

One-shot, current session only:

```powershell
ocr completion powershell | Out-String | Invoke-Expression
```

Persistent — generate the script once, then source it from your profile:

```powershell
ocr completion powershell > ocr.ps1
```

Add a line to your PowerShell profile that dot-sources `ocr.ps1`.

## Tips & gotchas

- `--audience agent` does **not** imply `--format json`, and `--format json`
  does not imply a quiet terminal. They control different things — quiet UI vs
  structured payload. `--format json` alone keeps progress visible on stderr;
  add `--audience agent` when you want it gone.
- `--background` is one of the highest-leverage flags for review quality —
  always pass the requirement / PR description when invoking from another
  agent.
- A file whose diff alone exceeds 80 % of `MAX_TOKENS` (`200000` by default)
  is dropped before the LLM is called. This is logged but does not fail
  the run.
- `MAX_TOKENS` caps the **prompt** only. The model's output is capped
  separately by `MAX_COMPLETION_TOKENS` (`16384`), so raising
  `--max-tokens` for a large-context model does not inflate output cost.
- The plan phase is **automatically skipped** when changed lines fall below
  both `PLAN_MODE_LINE_THRESHOLD` (`50`, applied to the largest single file
  in the group) and `PLAN_MODE_GROUP_LINE_THRESHOLD` (`100`, applied to the
  combined churn of a group with 2+ files).
- Files are bundled into semantic groups by one cheap metadata-only LLM
  call before review, so related changes (handler + service + test) are
  reviewed in a single conversation. Grouping failures fall back silently
  to one-file-per-group.
- `--effort high` is the cheapest quality lever when a review feels
  shallow; `--effort low` roughly halves cost versus the default when you
  just want a fast sanity pass.

## See Also

- [QuickStart](../quickstart/) — install and run your first review.
- [Configuration](../configuration/) — env vars and config keys behind the flags.
- [Review Rules](../review-rules/) — the `--rule` flag and rule resolution.
- [Integrations](../integrations/agent-skill/) — calling `ocr review` from agents and CI.
