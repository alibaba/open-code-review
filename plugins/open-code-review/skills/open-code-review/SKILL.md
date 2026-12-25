---
name: open-code-review
description: >
  Review workspace changes, PRs, commits, or branch comparisons with OCR's
  native review pipeline and independently configured model provider.
  Produces line-level findings and explains the behavior and impact of
  workspace and committed changes by default. Fixes code only when requested. Use when
  the user wants native mode or has an OCR provider configured. To use the
  host agent's model without separate OCR credentials, choose
  open-code-review-delegate instead. Also use to set OCR round effort
  (review rounds) or reasoning effort (model thinking depth).
license: Apache-2.0
compatibility: >
  Requires the `ocr` CLI installed (via `npm install -g
  @alibaba-group/open-code-review` or GitHub release binary). Requires a
  configured supported LLM provider before first run (protocols: Anthropic,
  OpenAI Chat Completions, OpenAI Responses, AWS Bedrock).
metadata:
  author: alibaba
  homepage: https://github.com/alibaba/open-code-review
  version: "1.0.0"
---

# Open Code Review

"Effort" names two settings — round effort and reasoning effort. Map every "effort" request with **Effort: two knobs** under Advanced Review Options before you act.

## Workflow

### Step 1: Gather Business Context

Analyze the review target (commits, branch, or changes) to extract concise business context. Pass this context via `--background` to improve review quality.

### Step 2: Run Code Review

**GitHub PR mode:** A bare positive number (e.g. `42`) selects a PR in the GitHub CLI's default repository for this checkout, which can be upstream of a fork. The `pr` prefix is optional. For a PR number or GitHub PR URL, run `python3 "$SKILL_DIR/scripts/review_pr.py" <id-or-url>` once, resolving `SKILL_DIR` from this installed skill. Forward an explicit `--repo OWNER/REPO` or `--background`. Read the printed `run.json` and its result file; report the resolved PR URL, reviewed revisions, freshness, and artifact path with Step 3. On failure report the failed step, not a fallback branch review. Only PR mode needs Python 3 and authenticated `gh`.

The GitHub PR helper requires `OCR_HOME` to be unset or empty. If it refuses a PR request for this reason, report that and stop; do not substitute a direct `ocr review`, which without revision flags reviews the workspace. The user can choose to rerun the helper with `OCR_HOME` unset, which uses the configuration in `~/.opencodereview`. For local changes or explicit revisions, `ocr review` supports custom storage.

PR mode uses built-in and user review rules, not rules from the PR. It stops if MCP servers are configured or the PR changes Git filtering metadata; do not bypass a policy stop.

**Otherwise run `ocr review` directly.** Do not probe with `command -v ocr` or `ocr --version` first; that adds an unnecessary tool call on the normal path.

For a fresh workspace, commit, or range review, run Review and Analysis together by default. Use `--format json` unless the caller requests another format. For workspace changes, omit revision flags; add `--commit` or `--from` only for committed changes. Pass business context via `--background` when available:

```bash
ocr review --audience agent --analysis --format json --background "business context here"
```

**Argument handling:**

- **Background context** (RECOMMENDED): use `--background "context"` or `-b "context"` to provide business context for better review quality
- **Default** (no user arguments): reviews staged, unstaged, and untracked changes (workspace mode)
- **Specific commit**: use `--commit` or `-c` to review a single commit against its parent
- **Branch comparison**: use `--from <ref>` and `--to <ref>` to review diff between two refs
- **Current branch against a base**: `--from <ref>` defaults the target to `HEAD`, equivalent to `--from <ref> --to HEAD`. This reviews committed changes from the merge-base to HEAD, excluding staged, unstaged, and untracked changes. Omit both refs to review workspace changes.
- **Timeout**: effective timeout per review group = `--timeout` × review rounds. Default `--timeout 15` with default round effort `medium` gives 30 minutes; `low`/`high` give 15/45 minutes. Rounds per preset: see **Effort: two knobs** under Advanced Review Options.
- **Concurrency**: default concurrency is 8 file workers; reduce with `--concurrency <n>` if rate limits are hit
- **Preview mode**: use `--preview` or `-p` to preview which files will be reviewed without running the LLM
- **Output file**: use `--output <path>` to write the full result to a file instead of stdout.

**Common invocation patterns:**

| User says | Command to run |
|-----------|---------------|
| "review my changes" / "review the working copy" | `ocr review --audience agent -b "context" --analysis --format json` |
| "review my changes, skip behavior analysis" | `ocr review --audience agent -b "context" --format json` |
| "review feature branch" | `ocr review --audience agent -b "context" --from <base> --to <branch> --analysis --format json` |
| "review the current branch against main" | `ocr review --audience agent -b "context" --from main --analysis --format json` |
| "review commit abc123" | `ocr review --audience agent -b "context" --commit abc123 --analysis --format json` |
| "what would be reviewed?" (dry-run) | `ocr review --preview` |

**Behavior and impact analysis:**

Omit `--analysis` for `--preview`, `--resume`, or `--format sarif`, and when the user explicitly asks to skip analysis. An explicit `--format text` still supports Analysis. If the caller explicitly requests an incompatible combination, explain the conflict instead of changing their target or format. Preserve their repository, revisions, background, and output path.

Workspace Review always uses a snapshot taken at startup; `--analysis` adds a task reading the same capture. Later edits are not included. External MCP tools are not started. If capture fails, report the error: neither task runs, and there is no live-read fallback.

Report files excluded with `snapshot_size_limit` as not captured, not missing or reviewed. An oversized untracked `.gitattributes` stops capture rather than changing how Git interprets other files. Project rules and their validated references are frozen separately at startup; Git-ignored rule inputs are not reviewable code.

**Output mode:**

- Always use `--audience agent` to suppress progress UI and emit only the final summary
- **Prevent output truncation**: For large reviews or restricted tool environments, pass `--output /tmp/ocr_out.txt` and inspect the file in full via a file reading tool instead of piping stdout through `tail` or `head`, which drops earlier review comments.

**On failure:** If `ocr review` exits non-zero (e.g. an LLM connection error), do not retry blindly — consult the Troubleshooting section below for the matching fix before re-running.

### Step 3: Verify and Report

Treat every OCR Review comment, including low-severity ones, as a claim for the host agent to check against the reviewed workspace or exact revisions. Trace the stated trigger to the claimed effect. For ordinary functional bugs, try the smallest safe, non-destructive check that exercises that path; compare with the base when the claim is a regression. In PR mode, inspect blobs at the recorded SHAs in the retained `worktree` from `run.json`, not the current branch. Do not run PR-supplied code, tests, or builds, bypass a policy stop, or try to exploit a suspected vulnerability.

After reporting the PR result and finishing any requested fixes, give the snapshot path and ask whether to discard it, including uncommitted edits and local-only commits. No answer means keep it. Cleanup preserves the report, manifest, and changes already pushed to the PR.

Only after explicit consent, run `python3 "$SKILL_DIR/scripts/review_pr.py" --cleanup <run.json>` for that run. If the user requested a push, first verify the intended commit is on the PR's remote head branch, for example by comparing it with `gh pr view <pr-url> --json headRefOid`. If the push fails or cannot be verified, keep the snapshot and explain why. Report any cleanup warning or refusal; do not bypass it.

For text and JSON alike, report findings in two groups, keeping OCR order within each. Keep OCR's claim, severity, category, location, and any suggestion distinct from the host's evidence:

- **Reproduced:** give the trigger, the check performed, and the observed result. A source observation can establish a directly inspectable fact; it is not a reproduction of predicted runtime behavior.
- **Uncertain:** say what was checked, why it did not settle the claim, and what evidence or maintainer decision would settle it. Include claims that could not be checked safely or within the available time. A passing unrelated test or a single unsuccessful attempt does not refute a claim.

Omit a claim from the default findings list only when specific evidence contradicts it. Keep the raw OCR result unchanged and provide its path when saved. If the user asks for the full OCR report, include the original comments separately, without internal fields such as `thinking`. Report Review coverage and gaps from `review_status` and `manifest.coverage` when available, even if neither group contains findings.

**Analysis (combined runs):** render the `analysis` Markdown directly, not `analysis_raw` or a paraphrase. Preserve headings, all table rows, lists, and caveats. Keep Analysis and PR snapshot details separate from host verification. Distinguish `analysis_meta.execution_status` from `analysis_meta.declared_completion`; report skipped, failed, or unverified Analysis without discarding Review. If the report cannot fit, identify what was omitted and give the full artifact path.

### Step 4: Fix

Before applying fixes, check whether the user requested automatic fixes:

- If the user explicitly requested "review and fix" or similar, proceed with automatic fixes
- If the user only requested "review" without fix intent, ask for permission before applying any changes

When fixing issues and suggestions:

- Focus on critical, high, and medium severity items
- Apply fixes only for verified issues when safe and well-defined; flag uncertain items for a decision instead
- For complex fixes requiring manual intervention, clearly describe what needs to be done
- Always verify fixes with the user before committing

**Handling mispositioned comments:**

When `start_line` and `end_line` are both `0`, the comment failed to locate the exact position in the file. In such cases:

1. Read the comment content to understand the issue
2. Examine the target file mentioned in the comment
3. Identify the relevant code section based on the comment's context
4. Verify the location and report the finding; if the exact position stays uncertain, report it at file level
5. Apply a fix or suggestion only when the user has authorized edits under Step 4

## Custom Review Rules

If the user wants project-specific rules, OCR resolves them in this priority order:

1. `--rule <path>` flag (highest)
2. `<repo>/.opencodereview/rule.json`
3. `~/.opencodereview/rule.json`
4. Built-in system defaults (lowest)

By default, the first matching user rule replaces the built-in system rule. Set `merge_system_rule: true` on a rule entry when the matched system rule and user rule should both be included.

Rule file format:

```json
{
  "rules": [
    {
      "path": "**/*.java",
      "rule": "All new methods must validate required parameters for null",
      "merge_system_rule": true
    },
    {
      "path": "**/*mapper*.xml",
      "rule": "Check SQL for injection risks and missing closing tags"
    }
  ]
}
```

To preview which rule applies to a file before reviewing:

```bash
ocr rules check src/main/java/com/example/Foo.java
```

## Advanced Review Options

Beyond the common flags above, `ocr review` exposes a few groups of controls. Run `ocr review --help` for the complete list.

**Scoping**

- `--exclude '<patterns>'` — comma-separated gitignore-style patterns (for example `--exclude '**/generated/*,**/testdata/*'`), merged with `rule.json` excludes.
- `--background-file <path>` — read review context from a Markdown file. Takes precedence over `--background`.

**Output**

- `--format text|json|sarif` — `text` is the CLI default; this skill uses `json` by default. Use `sarif` for code-scanning integrations such as GitHub Code Scanning, without Analysis.

**Model**

- `--provider <name>` / `--model <name>` — override the configured provider/model for this run only (for example, to recheck a diff with a different model; the user names the model, `ocr llm providers` lists the built-ins).

**Effort: two knobs**

- **Round effort**: config `effort`, or `--effort` for one run. Values: `low` | `medium` | `high` (default `medium`). Effect: review rounds per group (1/2/3), which multiplies `--timeout`.
- **Reasoning effort**: model thinking depth per LLM call. No CLI flag or dedicated key yet. How to set it depends on the protocol (next three bullets); accepted values are provider/model-dependent.
- **OpenAI-compatible providers**: set `extra_body.reasoning_effort`, e.g. `ocr config set custom_providers.<name>.extra_body '{"reasoning_effort":"high"}'` or `providers.<name>.extra_body` for a built-in provider. The set replaces the whole `extra_body` object, so re-include existing keys. With flat `llm.*` config (no named provider), set `llm.extra_body` instead.
- **Anthropic providers**: do not send `reasoning_effort`; the Anthropic API rejects unknown body fields. Control thinking only through explicit `extra_body` keys, e.g. `{"thinking": {"type": "enabled", "budget_tokens": 10000}}`.
- **ChatGPT plan provider**: `extra_body` accepts only `reasoning`, `text`, and `prompt_cache_key`. Set reasoning as the `reasoning` object, e.g. `{"reasoning": {"effort": "high"}}`, not flat `reasoning_effort`.

Apply these rules:

- `max` is a reasoning-effort value only, and only where the provider documents it. `ocr config set effort max` and `--effort max` fail: must be one of `low`, `medium`, `high`.
- Phrase mapping: "1 round effort" means round effort `low`. "AI effort", "thinking", or `max` means reasoning effort on the active provider (config `provider`); values set on inactive providers do nothing. To check current values, read `<OCR_HOME>/config.json` (default `~/.opencodereview/config.json`) directly — there is no `ocr config get`.
- Permanent config vs one run is the user's call. Ask when unspecified, naming the recommendation (permanent reasoning effort, round effort unchanged).
- One run, round effort only: `ocr review --effort low` (no config change needed).
- One run, reasoning effort only: probe in an `OCR_HOME` copy (see Probe first), then run `OCR_HOME=<copy> ocr review ...` and leave the real config unchanged. The GitHub PR helper refuses a set `OCR_HOME`, so for a PR run native `ocr review` directly, as GitHub PR mode describes.
- Do not use the dotted key `providers.<name>.extra_body.reasoning_effort` (or the `custom_providers.` form): the parser splits at the last dot, so `<name>.extra_body` becomes the provider name and the set fails. Set the whole `extra_body` object instead (above).
- Probe first: back up the real `config.json`, copy it to a temp `OCR_HOME`, apply the set there, and run `ocr llm test`. A pass proves the provider accepts the value; it does not prove the model honours the depth. Apply to the real config only after the probe passes, then re-read `provider`, `effort`, and the active `extra_body` in `<OCR_HOME>/config.json` (default `~/.opencodereview/config.json`) to confirm.

**Budget**

- `--max-tokens <n>` — per-group prompt ceiling; defaults to the configured value or the template default (`200000`).
- `--max-tokens-budget <n>` — cap total input + output tokens for Review. Checked before every LLM round: a group already over budget gets one final round to submit findings, no further groups are dispatched, partial results are still published, and skipped files are reported as `failed(budget)`.
- `--analysis-max-tokens-budget <n>` — separate soft token limit for Analysis only (default `0`, unlimited). Its usage is reported in `analysis_meta.usage`, not the Review summary.
- `--plan` — allow review planning for this run only. Planning is off by default. OCR decides whether each group needs a plan.
- `--no-filter` — keep all review comments and skip the LLM post-filtering call.

## Gotchas

- **LLM must be configured first** — `ocr review` will fail loudly if no LLM is reachable. See the Troubleshooting section below if this happens.
- **Working directory matters** — `ocr review` operates on the Git repo at the current directory. Use `--repo /path/to/repo` to run from elsewhere.
- **Untracked files are reviewed in workspace mode** — running bare `ocr review` includes staged, unstaged, *and* untracked changes. Stage selectively if you want narrower scope.
- **Large diffs may hit token limits** — `MAX_TOKENS` sets the prompt budget (`200000` in the review template; `ocr scan` uses `58888`); conversation context is compressed to stay within this prompt budget. Model output is capped separately by `MAX_COMPLETION_TOKENS` (`16384`). A file whose diff alone exceeds ~80% of `MAX_TOKENS` is skipped before the LLM is called.
- **Don't pass `--audience human`** — it streams progress UI that pollutes output. Always use `--audience agent`.
- **Comment language follows config** — the `language` config controls review comment language, defaults to `English`, and accepts any language name (for example `English` or `中文`).
- **Avoid output truncation** — Large review runs produce verbose output. Never pipe command output to `tail` or `head` as it drops review comments from earlier sections. Use `--output <path>` and read it in full.
- **Resume an interrupted review** — use `ocr review --resume <id>` without `--analysis`. Keep the original revision flags for a commit or range; omit them for a workspace. A workspace resume requires the same base and selected changes. Resume captures a new snapshot and verifies the parent input before reusing checkpoints, including for older live sessions. It does not rerun Analysis or fall back to live reads. Find the session ID with `ocr session list`.

## Validation

Check the exit code, output, and stderr for failures or coverage gaps. The exit code reflects Review, not Analysis: use the separate outcomes in Step 3 for combined runs.

## Troubleshooting

**CLI missing or too old**

- If `ocr` is not found, install the latest CLI with `npm i -g @alibaba-group/open-code-review@latest`.
- If OCR reports `unknown flag` for an option this skill uses, offer to upgrade with the same command and wait for approval. For a user-supplied option, check the spelling and subcommand first. Do not silently drop the flag.
- If OCR reports `--analysis is not available in workspace mode`, the installed CLI predates workspace analysis. Offer to upgrade and wait for approval; do not drop `--analysis` or switch to `--commit HEAD`.
- After installation or an approved upgrade succeeds, rerun the original command once. If it still fails, report the error rather than retrying or changing the request.

**`ocr review` fails with LLM connection error**

If OCR credentials are unavailable, offer `open-code-review-delegate` rather than requiring a new key. If that skill is missing, offer `npx skills add alibaba/open-code-review --skill open-code-review-delegate`. Do not switch modes without user agreement. To continue in native mode, diagnose the provider connection or configure it below; a host-agent login is not an OCR credential.

Interactive setup (recommended):

```bash
ocr config provider
```

Manual setup (alternative):

```bash
ocr config set llm.url https://api.anthropic.com/v1/messages
ocr config set llm.auth_token <api-key>
ocr config set llm.model claude-opus-4-6
ocr config set llm.use_anthropic true
```

Verify connectivity with `ocr llm test`. If credentials are needed for native mode, ask the user to configure them locally rather than paste secrets into the conversation. Never invent or hardcode API keys.

## References

- Full docs: https://github.com/alibaba/open-code-review
- NPM package: https://www.npmjs.com/package/@alibaba-group/open-code-review
- Issue tracker: https://github.com/alibaba/open-code-review/issues
