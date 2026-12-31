---
title: Architecture
---

`ocr review` pins both versions of the code before sending changes to the model. Related files share a conversation, but each file belongs to exactly one review group. Use `ocr review --preview` to inspect the inputs without calling the model.

## Review pipeline {#review-pipeline}

```mermaid
---
config:
  flowchart:
    rankSpacing: 24
    padding: 8
---
flowchart TD
    A["Git diff"] --> B["Filter & rules"]
    B --> C["Parallel groups"]
    C -.-> P["Plan"] --> M["Main"]
    C --> M
    M <--> T["Tools"]
    M --> D["Check findings"]
    D --> E["Text / JSON / SARIF"]
```

## Inputs and file selection {#review-inputs}

| Review input | New side | Old side |
| --- | --- | --- |
| `--from BASE --to HEAD` | Frozen head commit | Merge-base of the frozen endpoints, not the target branch tip |
| `--commit COMMIT` | Frozen commit | First parent, including for merge commits |
| Root commit | Frozen commit | Empty tree |
| Workspace review | Captured workspace | HEAD frozen at initialization, not its parent |
| Workspace before the first commit | Captured workspace | Empty tree |

Workspace reviews freeze HEAD (or the empty tree) and capture the new side once,
including non-ignored untracked files. Edits made after capture do not affect
patches, source reads, or the lines reported in comments. No lock or watcher is
needed. Capture failure stops Review; external MCP tools are not started because
they cannot be pinned. Workspace review does not need HEAD's parent, so a shallow
clone with a readable HEAD is supported.

**Selection order matters.** An `include` can override default path and extension filters, but not binary or secret-path exclusions, an explicit `exclude` or a directory already skipped by Git's diff provider. Deleted files and oversized patches are not dispatched as review targets. See [Review Rules](../review-rules/).

After filtering, `selectFiles` marks a Git diff without a hunk as `unchanged`.
The file stays in the prompt’s change list for context. OCR records it as
excluded and skips cost estimation and review for that file.

## Grouping and concurrency {#grouping}

Reviewing an API and its caller together can reveal a mismatch that neither diff shows alone. Putting every caller in the same prompt would crowd out the code that matters. OCR uses paths, source/test pairs and references in the diff to decide what belongs together.

By default, OCR groups two or three files locally. It usually combines them if additions and deletions total fewer than 200 lines. At 200 lines or more, it keeps strong links together and reviews the remaining files separately. With four or more files, OCR can still resolve clear groups locally. If the grouping is ambiguous, `GROUPING_TASK` can send the complete numbered file list and optional change evidence once, without patches.

The local planner makes the final decision, even if the model request fails. It checks a ten-file limit per group and the prompt budget. `--concurrency` limits the number of active groups (default: 8), each with its own conversation.

Each file has one owner. A group may also receive up to two related files as read-only evidence, selected from local links across group boundaries. This block is limited to 800 tokens and at most 10% of the prompt budget. A large patch becomes a path reference, not a partial diff. The plan and main prompts drop the block if necessary before dropping plan guidance or skipping a review. `code_comment` and cross-file relocation can only file findings on the group's own targets.

## Agent loop {#agent-loop}

1. **Plan** — Off by default. With `--plan`, larger changes can trigger a single checklist request per group. The model sees tool descriptions but cannot call tools. A failed plan does not block the review.
2. **Main** — The model calls [Built-in Tools](../tools/) to gather evidence, reports findings with `code_comment` and ends the round with `task_done`.
3. **`--effort`** — `low`, `medium` (default) and `high` allow up to 1, 2 and 3 review rounds. Later rounds see confirmed findings, not the original plan. A round with no new findings ends the review for that group.

`--max-tools` limits tool turns **within** a round. Cancellation, three consecutive turns without usable results or an exhausted budget can stop the loop early. Check warnings before treating an empty report as a clean review.

## Context and token budgets {#token-budgets}

The model needs the original instructions and recent tool results. OCR keeps the initial messages, summarizes older exchanges and preserves as many recent complete turns as fit. The thresholds below use a local token estimate, not the provider's exact count.

| Limit | Effect |
|---|---|
| `--max-tokens` | Input ceiling per task. Output has its own limit (`MAX_COMPLETION_TOKENS`). |
| > 60% | Start background compression. |
| ≥ 80% | Compress synchronously. Stop the loop if the result still reaches 80%. |
| `--max-tokens-budget` | Soft limit across the review, input plus output. `0` removes this limit, not compression. |

## Findings and output {#findings}

Workers match `existing_code` to the diff while the agent continues. If matching fails, OCR can ask the model to relocate the snippet. A line number of `0` means no location was confirmed. After the workers finish, a filter checks findings against the diff and removes demonstrably incorrect ones.

`--format` selects text, JSON or SARIF. With `--analysis`, a separate task reports behavior and impact alongside the review (text or JSON only). Check its status separately. Inspect the JSONL session in [Session Viewer](../viewer/) or trace the stages with [Telemetry](../telemetry/).

<details>
<summary>When can I resume a review? (<code>--resume</code>)</summary>

OCR reuses results for files already reviewed and checks the rest. The selected changes must match the saved session, and OCR must be able to verify the following:

- **Workspace:** `HEAD` and the review input match the saved session.
- **Commit or range:** both endpoints resolve to the same revisions as in the saved session. Matching patches alone are not enough.

If OCR cannot verify the inputs, start a new review.

</details>

## Core modules {#modules}

| Source | Responsibility |
|---|---|
| [`cmd/opencodereview`](https://github.com/alibaba/open-code-review/tree/main/cmd/opencodereview) | CLI and output |
| [`internal/diff`](https://github.com/alibaba/open-code-review/tree/main/internal/diff) | Git comparisons |
| [`internal/agent`](https://github.com/alibaba/open-code-review/tree/main/internal/agent) | Selection, grouping and dispatch |
| [`internal/config/template`](https://github.com/alibaba/open-code-review/tree/main/internal/config/template) | Task prompts and limits |
| [`internal/config/rules`](https://github.com/alibaba/open-code-review/tree/main/internal/config/rules) | [Review Rules](../review-rules/) |
| [`internal/llmloop`](https://github.com/alibaba/open-code-review/tree/main/internal/llmloop) | Tool loop and compression |
| [`internal/tool`](https://github.com/alibaba/open-code-review/tree/main/internal/tool) | [Built-in Tools](../tools/) |
| [`internal/session`](https://github.com/alibaba/open-code-review/tree/main/internal/session) | Session storage and checkpoints |

[Contributing](../contributing/) · [CLI Reference](../cli-reference/)
