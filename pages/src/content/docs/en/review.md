---
title: Code Review
---

Use `ocr review` for changes and `ocr scan` for whole files, even without a diff. [Code Scan](../scan/)

## Review local changes {#workspace}

Preview the selected files and exclusions without calling a model:

```bash
ocr review --preview
```

The default scope includes staged, unstaged and untracked files not ignored by Git. If a file is missing, check its exclusion reason before changing the rules.

Before running a native review, connect a model. OCR sends the selected changes and relevant code context to that provider. [Model Configuration](../configuration/)

```bash
ocr review
```

## Review a branch {#branch}

```bash
ocr review --from main --to HEAD
```

Review commits on the current branch since it diverged from `main`, excluding local edits. Replace `main` with your base branch.

## Review one commit {#commit}

```bash
ocr review --commit HEAD
```

Replace `HEAD` with a commit hash to check an earlier change.

## Analyze the impact of a change {#analysis}

A review looks for defects. Add `--analysis` to investigate **what changes, who is affected, and what to verify before merging** in parallel with the review.

For example, a PR might change the response to an empty cart at checkout from `200` to `400`. Even if that is intentional, can older clients handle the error?

From the PR branch, compare it with its base branch, `main`:

```bash
ocr review --from main --analysis
```

You can also analyze local changes (`ocr review --analysis`) or a single commit (`ocr review --commit HEAD --analysis`).

Run `ocr viewer` and open the session. **Review** lists findings. **Analysis** shows the impact report. Select a numbered citation to inspect the evidence.

> Analysis uses additional tokens and cannot run with `--preview`, `--resume`, or `--format sarif`. Check the **Analysis** status separately: a successful review does not mean the analysis finished.

## Provide context {#context}

For a single review, describe the expected behavior inline or pass a short requirements file. For conventions that apply to every change, use project rules.

```bash
ocr review --background "Reject orders with an empty cart."
```

```bash
ocr review --background-file requirements.md
```

[Reviewing against requirements](../reviewing-requirements/) · [Review Rules](../review-rules/)

## Balance speed and depth {#effort}

Use `low` for quick feedback. The default is `medium` unless configured otherwise. `high` allows more rounds for critical changes and may use more time and tokens.

```bash
ocr review --effort low
```

## Read the results {#results}

Check the file count and warnings first. Zero comments means no findings were reported, not that every file was checked. If the run was skipped, preview the scope. If it was partial, check which files were missed before relying on the results.

Follow the path and line number to check each suggestion against your code. Open the session to compare findings and mark fixes. [Session Viewer](../viewer/)

## Resume interrupted work {#resume}

Find the session ID and repeat the original scope. Start a new run if the input has changed.

```bash
ocr session list
ocr review --resume <session-id>
```

[CLI Reference](../cli-reference/) · [FAQ](../faq/)
