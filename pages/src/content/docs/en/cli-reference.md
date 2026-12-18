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
| `--no-filter` | — | `false` | Keep the comments from every review subtask by skipping global verification and deduplication. |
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
| `--analysis`                       | —     | off                        | Run Behavior/Impact analysis alongside a fresh workspace, commit, or range review (text or JSON only). In workspace mode both tasks use one private snapshot; later edits are not included. External MCP tools are not started for a snapshot because their reads cannot be pinned. If capture fails, neither task starts. Not compatible with preview or resume. Analysis has 300 investigation rounds, independent of `--max-tools`, plus at most one submission-only round if the budget is exhausted. A failed or skipped analysis does not change the Review exit status. |
| `--analysis-max-tokens-budget <n>` | —     | `0` (unlimited)            | Set a soft limit on total input and output tokens for Analysis only. One additional model request can run concurrently with Review. Inspect `analysis_meta.usage` and `analysis_meta.execution_status` in JSON.                                                                                                                                                                                                                          |
| `--max-tokens-budget <n>`          | —     | `0` (unlimited)            | Cap total input + output token usage for the review. Checked before every LLM round: a subtask already over budget gets one final round to submit findings and is reported as `failed(budget)`, no further subtasks are dispatched, and the CLI emits available results.                                                                                                                                                                 |
| `--provider <name>`                | —     | —                          | Select a configured provider for this run. Names under both `providers` and `custom_providers` are accepted.                                                                                                                                                                                                                                                                                                                             |
| `--model <name>`                   | —     | —                          | Override the resolved LLM model for this run (e.g., `claude-opus-5-5`).                                                                                                                                                                                                                                                                                                                                                                  |
| `--max-git-procs <n>`              | —     | `16`                       | Maximum number of concurrent Git subprocesses across Review and Analysis combined.                                                                                                                                                                                                                                                                                                                                                       |

> Mode flags are mutually exclusive: pass either `--from`/`--to`, or
> `--commit`, or neither (workspace mode). Mixing them is a hard error.
> Every workspace review captures tracked files and non-ignored untracked files once, without changing your index, refs, or object store. The patch, source tools, and comment line numbers use that capture; subsequent edits belong to the next review. No external MCP server or setup command is started.
> An untracked file larger than 8 MiB is omitted only if its path is new relative to the base. Preview and Review list the path (`snapshot_size_limit` in JSON). If the path existed in the base or is a `.gitattributes` file at any depth, capture stops: omitting attributes could change how other files are reviewed. Unresolved merges, submodules, skip-worktree or split indexes, and unsupported Git view overrides still prevent capture. There is no live-read fallback.

Workspace reviews, including `--preview` and `--resume`, skip untracked nested Git repositories. Their files are not available to source tools. Capture stops if a nested repository replaces a file or directory in the base revision. Tracked submodules remain unsupported.

Workspace `--preview` uses the same selection on a short-lived capture, without copying ordinary new files under excluded dependency directories such as `node_modules/`. It creates no session and contacts no model.

Workspace reviews load project rules and validate their references at startup, independently of the code snapshot. Git-ignored rule inputs still apply but are not exposed as code. Invalid references stop the review. The resolved rule text and filters are frozen for the run and included in the rule configuration digest. Global rules and explicit `--rule` inputs are also loaded once at startup.

> `--resume` works with range, commit, and workspace reviews and cannot be
> combined with `--preview`.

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

OCR compares the captured workspace with `HEAD` (or the empty tree before the first commit). The snapshot includes staged and unstaged changes and non-ignored untracked files. If you stage a file and then edit it, the content at capture time is what gets reviewed. An empty diff does not fall back to the index. Use `--preview` to see which files would be selected.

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
Verify and Analysis use the same rule for their change lists. An ignored file
can still be read as context. In all review modes, `--exclude` and `rule.json`
exclusions prevent Verify and Analysis tools from reading matching files or
patches, searching their contents, or finding them by name on either side of
the comparison. The change list can still show paths and exclusion reasons.
For a rename, a match on either path hides the whole patch. A path that does
not match remains readable as context on its own side of the comparison.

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

### Comment verification

After all review groups and rounds finish, Review decides whether to verify their comments together. `--no-filter` disables verification, and a review with no candidates makes no verification request.

Review always keeps a single candidate without verification. For multiple candidates, Review skips verification and keeps them all when **all three** conditions hold:

- There are 2 to 5 candidates.
- Files selected for review have at least 100 changed lines in total (insertions plus deletions, excluding whole-file deletions and filtered files).
- Candidate paths match at most one current review group. Unmatched paths do not count as a group. Two matching groups trigger verification even if other paths are unmatched.

When Verify runs, it looks for likely errors and duplicates first. It reads additional code only to resolve specific doubts or potential duplicates. It removes claims contradicted by source evidence and keeps one original comment per confirmed duplicate group, even across files. Unchecked or inconclusive claims stay in the report as `uncertain`. Verification never rewrites a comment or moves it to another line.

Verify receives the same comparison as Review: pinned commits for a range or single commit (an empty base for a root commit), or the same workspace snapshot captured at review startup, unaffected by later edits. Its opening request contains all candidates, the review background if supplied, and a changed-file list. Excluded entries can show paths and exclusion reasons, not file contents. Candidate paths come first when the list must be shortened.

Verify and Behavior analysis use the same comparison endpoints and file access rules, but their changed-file lists can differ. For a commit or range, Verify uses Git's rename detection from Review. If an added or deleted path falls outside the authorized scope, Analysis detects only exact renames to avoid reading excluded files. It can therefore list an edited rename as a deletion and an addition even when the excluded path is unrelated.

Verify reads code and patches on demand. If Verify stops early, Review applies valid decisions already received and keeps the remaining candidates. A duplicate is removed only if its representative has a supported, retained verdict.

Session comment exports show the published result. A resumed review applies the same rules to the combined candidates from unfiltered file checkpoints and newly reviewed files. Reused files count toward the changed lines but are not grouped again. Even a previously rejected candidate can reappear if verification is skipped.

In a Review JSON report, `comments` still contains only the published findings. The top-level `verification` records `status`, `elapsed` (rounded to seconds like `summary.elapsed`), token usage (`tokens`), and the `input`, `kept`, `rejected` and `duplicates` counts. `decisions` lists only applied verdicts, in candidate order; `kept` also counts candidates without a verdict. Each identifies the candidate by its run-local `id` and its original `comment` (path, text and known line range). `fact` is the model's assessment (`supported`, `refuted`, `uncertain`); `action` is the applied result (`keep`, `reject`, `duplicate`). Decisions do not include a written rationale. `duplicate_of` points directly to the kept candidate's ID, not an index into `comments`.

`complete` means every candidate received a valid verdict. `partial` includes a warning and a `reason`; it can have some applied decisions or none. `skipped` means verification was bypassed (`disabled`, `no_candidates`, `review_incomplete` or `sparse_findings`), with `elapsed: "0s"` and no decisions. `sparse_findings` covers both a single candidate and multiple candidates meeting the three conditions above.

Verify compresses investigation history when the context window fills. Running out of investigation rounds allows one final verdict-only request if token budget remains. Exhausting the cumulative token budget stops new requests, including compression; it does not invalidate verdicts returned by a request already sent.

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
  commit reviews there is no user commit to pin. Plain `--resume` captures once, verifies the selected patches, and uses that
  same capture for the remaining Review tasks. No previous snapshot or temporary
  commit SHA is needed. An older live session can resume when its recorded
  input can be verified. If an omitted file might have been selected by the old provider, resume is rejected. If Git attributes change the added lines relative to a verified live checkpoint, that file is reviewed again. Resume never starts Analysis or reads live source files. Identity
  is computed from the selected, parsed diff, not
  from a byte-for-byte snapshot of the worktree: staging a new regular text file or changing its final newline does not alter its identity. A newline in a symlink target is significant. An LF/CRLF-only change in text normalizes to the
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
- if a group stopped before completing its first round, all its files are reviewed again, even if it reported a candidate. If a later round hits a tool or token limit or a provider error, the checkpoint retains only candidates through the last completed round. Candidates from the interrupted round can still appear in the current report. A completed group's files can be reused even if Verify rejected every candidate. A missing or unreadable file checkpoint costs only that file its reuse
- if the input still matches but the parent used an older, filtered checkpoint format (or an unknown one), resume warns and reviews the files again without importing old comments. A format change is not a source change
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
| `verification` | Review only. [Comment verification](#comment-verification) status, elapsed time, counts, and applied decisions with their original comments. |
| `tool_calls` | Review totals include tools executed by the review groups and by global verification, including `submit_verdicts`. A failed attempt still counts if a retry succeeds. Failure details use the shared call sequence and the task key `__verify__` for verification. |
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

**Automated checks.** `complete` describes file coverage. A review can still
exit `0` with `status: complete` after a rejected `code_comment` call. A later
successful call may submit different findings, even in the same task. It cannot
prove that the rejected findings were resubmitted.

If your CI requires full coverage and no rejected comment submissions, require
`status` to be `complete` and check that `tool_calls.failure_by_tool.code_comment`
is zero or absent. Inspect `tool_calls.failure_details` for individual failures.
This policy does not block a review solely because a `code_search` call failed.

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
