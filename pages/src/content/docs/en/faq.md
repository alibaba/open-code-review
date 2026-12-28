---
title: FAQ
---

## Configuration & startup

### `no valid LLM endpoint configured`

Run `ocr config provider` in your terminal. If you want to use your coding agent’s model instead, choose the delegate skill. [Model Configuration](../configuration/) · [Delegation Mode](../integrations/delegate/)

### `ocr llm test` shows the wrong source

Check the `Source` line. A saved provider takes precedence over endpoint environment variables. Use `--provider` to switch for one run. [Advanced Configuration](../advanced-configuration/#configuration-file)

### 401 / 403 from `ocr llm test`

Check that the credential belongs to the selected provider, has not expired and grants access to the requested model. Reconfigure it locally, not in an agent chat.

```bash
ocr llm test
```

### `not a git repository`

Run inside a Git worktree or pass `--repo /path/to/repo`.

### "No tool calls parsed" (local models / Ollama)

Check that the model and endpoint support native tool calls. For a slow local model, check the timeout settings. [Advanced Configuration](../advanced-configuration/#timeouts)

## Filtering & rules

### My file isn't being reviewed

Add `--preview` to the same command to see exclusions without calling the model. For the latest commit:

```bash
ocr review --commit HEAD --preview
```

[Review Rules](../review-rules/#how-files-are-filtered)

### My custom rule isn't firing

Check `Source` and `Pattern`. The first matching rule wins. Put the more specific path first.

```bash
ocr rules check src/api/user.go
```

## Reviews

### A file shows zero comments — was it actually reviewed?

Open the session in `ocr viewer` and check **Files Reviewed**. A file can be reviewed without generating any comments. [Session Viewer](../viewer/)

### Token threshold exceeded

Split a large change into smaller commits or exclude generated files. Retry with a narrower scope before increasing limits.

### How do I enable review planning?

Review planning is off by default. With `ocr review --plan`, OCR decides whether each group needs a plan. The flag applies only to this run.

### "Max tool requests reached"

The model ran out of tool rounds. Look for repeated errors in the session before raising `--max-tools`. [Session Viewer](../viewer/)

### Why did the command fail after reporting findings? {#some-sub-agents-fail-why-is-the-exit-code-non-zero}

A timeout or provider error can leave part of the change unchecked. Read the warnings and `manifest.coverage.failed` before retrying. [Exit codes](../cli-reference/#exit-codes)

## Output & integration

### `--audience agent` still has progress lines

`--audience agent` hides progress, not errors on stderr. To save JSON separately:

```bash
ocr review --audience agent --format json -o review.json
```

### `comments: []` {#json-output-is-filesreviewed-0-comments}

`skipped` means nothing was reviewed. With `status: complete`, OCR finished reviewing the selected files without reporting findings. [JSON](../cli-reference/#json)

### Where do session JSONLs live?

`<OCR_HOME>/sessions/` (`~/.opencodereview/sessions/`) · [Advanced Configuration](../advanced-configuration/)

## Performance & cost

### How can I tell what tokens cost what?

`ocr viewer` → **Token Usage** · [Session Viewer](../viewer/) · [Telemetry](../telemetry/)

### How do I reduce LLM calls?

Exclude generated files and try `--effort low` for a quick check. For large changes, set a token budget and check for partial results. [Advanced Configuration](../advanced-configuration/)

```bash
ocr review --effort low --exclude '**/generated/**'
```

## Privacy & security

### Does OCR send my code anywhere?

`review` sends changes and relevant code to the selected model provider. `scan` sends entire files. Delegation uses your agent’s model. Local logs can also contain code. [Telemetry](../telemetry/#content-logging)

### Can I redact secrets before they're sent to the LLM?

OCR does not automatically redact secrets in file contents. Remove them from the changes and any context before sending code. Do not post sensitive logs in public issues.

## Misc

### Where's the changelog?

[GitHub Releases](https://github.com/alibaba/open-code-review/releases)

### How do I uninstall?

[Installation](../installation/) · [Advanced Configuration](../advanced-configuration/)
