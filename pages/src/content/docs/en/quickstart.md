---
title: Quick Start
---

Get your first code review running in a Git repository. Both paths use Git 2.41+ and the `ocr` CLI.

<!-- agent -->

## 1. Install the skills {#install-skills}

Run this in your project. Select your agent (Claude Code, Codex, Cursor or another supported agent), then choose a skill using step 2.

```bash
npx skills add alibaba/open-code-review
```

If `ocr` is missing, the agent can install it with permission. For manual setup, see [Installation](../installation/).

## 2. Choose who reviews {#choose-mode}

- **Native mode (recommended)** `open-code-review` — OCR’s dedicated review agent runs the full review, including locating and rechecking findings. First, configure a model with `ocr config provider` in your terminal.
- **Delegation mode** `open-code-review-delegate` — Use your agent’s model and quota. No separate OCR credentials needed.

## 3. Ask your agent {#ask-agent}

Send either prompt in your agent chat. For delegation, replace `open-code-review` with `open-code-review-delegate`.

**Review local changes**

```text
Use open-code-review to review my local changes.
```

**Review a GitHub PR**

Replace the example URL with the full link to your PR. PR reviews require an authenticated GitHub CLI (`gh`). Native mode also requires Python 3.

```text
Use open-code-review to review this PR: https://github.com/alibaba/open-code-review/pull/2471
```

Check the agent’s report for files reviewed, findings and anything it could not verify.

[Coding Agents](../integrations/coding-agents/) · [Delegation Mode](../integrations/delegate/) · [FAQ](../faq/)

<!-- cli -->

## 1. Install the CLI {#step-1-install-the-cli}

```bash
npm install -g @alibaba-group/open-code-review
```

This command requires Node.js. For other installation options, see [Installation](../installation/).

## 2. Connect a model {#step-2-configure-an-llm}

```bash
ocr config provider
```

Choose a provider, authenticate and select a model. OCR tests the connection automatically.

## 3. Run a review {#step-4-run-your-first-review}

Choose one command based on what you want to review. OCR sends changes and relevant code to your model provider.

```bash
ocr review  # Review uncommitted changes
```

```bash
ocr review --commit HEAD  # Review the latest commit
```

```bash
ocr review --from main  # Review changes committed on this branch since it diverged from main
```

Append `--preview` to the command you choose to check its scope without calling the model, e.g. `ocr review --preview`.

Look for file and line numbers, then the summary. For example:

```text
─── src/checkout.ts:24 ───
An empty cart passes this check.
[ocr] Summary: 1 file(s) reviewed, 1 comment(s), ...
```

[Code Review](../review/) · [Code Scan](../scan/) · [Session Viewer](../viewer/) · [FAQ](../faq/)
