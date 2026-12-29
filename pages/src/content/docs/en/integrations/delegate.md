---
title: Delegation Mode
---

Your coding agent reviews the code with its own model. OCR selects the files and supplies the rules. You do not need to configure a model in OCR.

To use your agent’s subscription, ask for `open-code-review-delegate`. Your agent’s usage limits and fees still apply.

## Prerequisites

The `ocr` CLI must be installed:

```bash
which ocr || npm install -g @alibaba-group/open-code-review
```

## Install the skill / command

### Any agent — Skill

```bash
npx skills add alibaba/open-code-review --skill open-code-review-delegate
```

Or copy the manifest manually:

```bash
cp -R /path/to/open-code-review/skills/open-code-review-delegate ~/.claude/skills/
```

## Run a review {#usage}

```text
Use open-code-review-delegate to review my local changes.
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

## Workflow

The host agent selects files with `ocr delegate preview`, loads their rules with `ocr delegate rule` and reads the diffs with Git. It reports findings and lists any skipped files.

<details>
<summary>ocr delegate preview / ocr delegate rule</summary>

### Step 1: Preview — determine what to review

Outputs:

- **mode** — workspace / range / commit
- **ref metadata** — from, to, commit, merge\_base
- **Reviewable file list** — paths, status, insertions/deletions
- **Excluded files** — with exclusion reason

Common invocations:

| Scenario                    | Command                                         |
| --------------------------- | ----------------------------------------------- |
| Workspace changes           | `ocr delegate preview`                          |
| Branch comparison           | `ocr delegate preview --from main --to feature` |
| Current branch against main | `ocr delegate preview --from main`              |
| Single commit               | `ocr delegate preview -c abc123`                |

### Step 2: Get rules for files

```bash
ocr delegate rule [--from <ref> [--to <ref>]] [--commit <hash>] <path1> <path2> ...
```

Pass the reviewable paths from Step 1. Output is grouped by rule
content — files sharing the same rule appear under one group, avoiding
repetition.

### Step 3: Get diffs

Choose the diff command using the mode and refs from Step 1. Use `git --no-pager` for every Git call during the review.

The diff commands disable external diff programs, text conversion, and color to produce plain patches.

**Range mode** (merge\_base provided):

```bash
git --no-pager diff --no-ext-diff --no-textconv --no-color <merge_base>..<to> -- "<path>"
```

**Commit mode**:

```bash
git --no-pager show --no-ext-diff --no-textconv --no-color <commit> -- "<path>"
```

**Workspace mode**:

```bash
git --no-pager diff --no-ext-diff --no-textconv --no-color HEAD -- "<path>"        # tracked files
cat "<path>"                     # new untracked files
```

To read context:

```bash
git --no-pager log --no-color --oneline -- "<path>"
git --no-pager blame --no-textconv -- "<path>"
git --no-pager show --no-ext-diff --no-textconv --no-color "<ref>:<path>"
```

For large diffs, add `--output="<absolute-diff-file>"` to the command for the selected mode. Choose a unique absolute path outside the repository and create its parent directory. Use the same path in file-reading tool calls:

```bash
git --no-pager diff --no-ext-diff --no-textconv --no-color --output="<absolute-diff-file>" <merge_base>..<to> -- "<path>"
```

After Git exits with code 0, read and review the entire file in chunks, then remove it. If Git fails or times out, retry or record `skipped` with the error. Check unexpectedly empty output against a fresh preview.

### Step 4: Review each file

For each reviewable file:

1. Get its diff (Step 3)
2. Consult the matching Rule Group (Step 2) as the review checklist
3. Conduct a thorough review, using context exploration as needed

Record each previewed `(path, status)` as `reviewed` or `skipped`. Give a reason for every skipped entry, and report `total_files`, `reviewed_files`, `skipped_files`, and `coverage_rate`.

### Step 5: Report

Classify each finding by severity:

- **Critical/High** — bugs, security issues, data loss risks. Always report.
- **Medium** — performance concerns, error handling gaps. Report with context.
- **Low** — style nits, minor suggestions. Discard silently unless clearly valuable.

</details>

## Sub-commands reference

| Command                       | Purpose                                   |
| ----------------------------- | ----------------------------------------- |
| `ocr delegate preview`        | List reviewable files + mode/ref metadata |
| `ocr delegate rule <path...>` | Resolve review rules grouped by content   |

## Shared flags

Both subcommands accept `--from main` as shorthand for `--from main --to HEAD`. Range review compares `merge-base(from, to)..to` and excludes staged, unstaged, and untracked changes; omit range/commit flags for workspace mode. Pass the same range or commit flags to `preview` and `rule` so they use the same target. Range and commit flags are mutually exclusive.

| Flag                           | Description                                                             |
| ------------------------------ | ----------------------------------------------------------------------- |
| `--from <ref>`                 | Source ref for range mode                                               |
| `--to <ref>`                   | Target ref for range mode; defaults to `HEAD` when `--from` is supplied |
| `-c, --commit <hash>`          | Single commit mode                                                      |
| `--repo <path>`                | Repository root (default: cwd)                                          |
| `--rule <path>`                | Custom rule.json path                                                   |
| `--exclude <patterns>`         | Comma-separated exclude patterns                                        |
| `-b, --background <text>`      | Business context                                                        |
| `-B, --background-file <path>` | Business context from Markdown file (takes precedence over `-b`)        |
| `-f, --format <format>` | Output format: `text` (default) or `json`. Use `json` for scripts. |
| `--max-git-procs <n>` | Maximum concurrent Git processes (default: 16). |

[Coding Agents](../integrations/coding-agents/) · [FAQ](../faq/)
