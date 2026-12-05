---
title: Command（Claude Code Plugin）
sidebar:
  order: 2
---

Install the bundled command to run OCR reviews inside
[Claude Code](https://docs.anthropic.com/en/docs/claude-code). The command
verifies OCR's findings and applies safe, appropriate fixes by default.

## What ships in the repo

The repo ships a Claude Code plugin under
[`plugins/open-code-review/claude-code/`](https://github.com/alibaba/open-code-review/tree/main/plugins/open-code-review/claude-code).
The command prompt itself lives at
[`plugins/open-code-review/claude-code/commands/review.md`](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/claude-code/commands/review.md)
and is the source of truth for the workflow described below.

## Install

### Option 1: Plugin marketplace (recommended)

Run these two commands **inside Claude Code**:

```bash
/plugin marketplace add alibaba/open-code-review
/plugin install open-code-review@open-code-review
```

This registers the `/open-code-review:review` slash command and keeps
it updateable through `/plugin`.

### Option 2: Copy the command file directly

If you'd rather skip the plugin marketplace, drop the command file
straight into `.claude/commands/`. This registers as `/open-code-review`
(without the `:review` suffix).

**Project-level** (commit alongside the repo so the team shares it):

```bash
mkdir -p .claude/commands
curl -o .claude/commands/open-code-review.md \
  https://raw.githubusercontent.com/alibaba/open-code-review/main/plugins/open-code-review/claude-code/commands/review.md
```

**User-level** (available in every project on the machine):

```bash
mkdir -p ~/.claude/commands
curl -o ~/.claude/commands/open-code-review.md \
  https://raw.githubusercontent.com/alibaba/open-code-review/main/plugins/open-code-review/claude-code/commands/review.md
```

### Other agents with command support

The command file is plain markdown with a single frontmatter field —
nothing about it is Claude-Code-specific. If your agent supports a
similar **command** convention (markdown prompts loaded as invokable
commands from a directory), the file-copy recipe above is the install
path: drop `open-code-review.md` into whichever directory your agent
reads commands from, and invoke it the way your agent invokes
commands. The prompt body is agent-agnostic — it just tells the model
which `ocr` flags to pick and how to triage the output.

> **Tip:** if you don't want to configure an LLM yourself, try
> [Delegation Mode](../delegate/) — it lets the host agent (Claude Code)
> supply the model, so no separate LLM setup is needed.

## Use

In Claude Code, invoke the command by name. Use `/open-code-review:review`
if you installed via the plugin marketplace, or `/open-code-review` if
you copied the file directly:

```
/open-code-review:review
/open-code-review:review review this PR against main
/open-code-review:review focus on race conditions in commit abc123
```

The prompt parses your request and picks the right `ocr review` flags:
no arguments → workspace mode (staged + unstaged + untracked), mention
of a commit → `--commit`, mention of a branch range → `--from` / `--to`.
You can also pass OCR flags through directly (e.g.
`/open-code-review:review --commit abc123` or `--from main --to feature`).

## What the command does

1. **Run the review.** Invoke `ocr review --audience agent --format json` with
   the flags inferred from your request. You can pass requirement context with
   `--background`. An explicit `--format` takes precedence. The wait budget
   accounts for OCR's configured timeout, review effort, and batch count.
2. **Verify and report findings.** Verify every OCR finding against the code
   under review and keep its original severity (`critical`, `high`, `medium`,
   or `low`). Report findings under **Reproduced** or **Uncertain** and explain
   the uncertainty. Omit findings only when the evidence contradicts them.
   Include review coverage and any gaps, even when there are no findings.
   If you request `--analysis` for a commit or range review, the command
   presents the Analysis Markdown separately and distinguishes its execution
   status from the completion status reported by the model.
3. **Fix.** By default, apply safe, well-defined fixes for verified findings
   that warrant a change. The reviewed code must match the affected code in
   the working tree, and the fix must preserve existing edits.
   Ask for “review only” or “do not modify files” to skip all edits.

You can edit the local prompt to change the command's defaults. Claude Code
rereads the file on each invocation.

## See Also

- For reviews that require permission before applying fixes, use the
  [Agent Skill](../agent-skill/).
