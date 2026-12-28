---
title: Advanced Configuration
---

For interactive setup, see [Model Configuration](../configuration/) · [Shared options](../cli-reference/#shared-options)

## Configuration file and precedence {#configuration-file}

`ocr config set` saves values in `~/.opencodereview/config.json` by default. `--provider` and `--model` only affect the current run.

For a native review, an explicit `--provider` selects that provider. Otherwise OCR checks saved configuration first, then `OCR_LLM_*`, then Claude Code environment variables and shell configuration. `ocr llm test` shows the source in use.

Save a default with `ocr config set effort low`. Restore it with `ocr config unset effort`.

## Non-interactive setup (CI / no-TUI environments)

For a clean CI runner, supply all three endpoint variables together. Inject the token as a CI secret. Select the protocol that matches your endpoint.

```bash
export OCR_LLM_URL="https://api.openai.com/v1/chat/completions"
export OCR_LLM_TOKEN="$OPENAI_API_KEY"
export OCR_LLM_MODEL="gpt-4.1"
export OCR_LLM_PROTOCOL=openai
ocr llm test
```

### Reuse existing environment variables

| Field | Notes |
| --- | --- |
| `OCR_LLM_URL` | API endpoint |
| `OCR_LLM_TOKEN` | API key |
| `OCR_LLM_MODEL` | Model ID |
| `OCR_LLM_PROTOCOL` | `anthropic` / `openai` / `openai-responses` · Overrides `OCR_USE_ANTHROPIC`. |
| `OCR_LLM_AUTH_HEADER` | Anthropic: `x-api-key` / `Authorization` |
| `OCR_LLM_EXTRA_HEADERS` | `key=value,key2=value2` |
| `OCR_LLM_TIMEOUT` | Request timeout in seconds, overrides `timeout_sec`. |
| `OCR_LANGUAGE` | Comment language if `language` is empty. |
| `OCR_HOME` | Absolute storage path. Default: `~/.opencodereview`. |

Claude Code: `ANTHROPIC_BASE_URL` + `ANTHROPIC_AUTH_TOKEN` + `ANTHROPIC_MODEL`.

## Provider settings {#provider-options}

Use `providers.<name>` for presets and `custom_providers.<name>` for your own gateways. Select a new name before setting its fields, especially if it contains dots.

### Provider name matching {#provider-name-matching}

`ocr config`, the interactive pickers and `--provider` in `review` and `scan` use the same rules to find a saved provider.

- OCR tries the exact spelling first. If only one key matches ignoring case, OCR uses that key and keeps its spelling.
- The first time you save a built-in provider, OCR uses the preset name (`openai`). A new custom provider keeps the name you enter (`My-Gateway`).
- If both `OpenAI` and `openai` exist, use the exact spelling. `OPENAI` lists the matching names in sorted order and stops before writing settings or sending a request. This also applies to custom providers.

OCR keeps existing keys separate and leaves model IDs unchanged. When creating or renaming a custom provider, choose a name that differs from all other providers and reserved presets even when ignoring case.

The Official tab shows one row per preset. To switch between saved variants, run `ocr config set provider <name>` with the exact spelling.

### Overriding a built-in provider's Base URL

Point only at a gateway you trust: it will receive credentials and code. ChatGPT does not allow endpoint overrides. [Sign in with ChatGPT preview](../chatgpt-preview/)

```bash
ocr config set providers.openai.url https://gateway.example.com/v1
```

### Custom providers

| `protocol` | API | `url` |
| --- | --- | --- |
| `openai` | Chat Completions | `https://api.openai.com/v1` |
| `openai-responses` | Responses | `https://api.openai.com/v1` |
| `anthropic` | Messages | `https://api.anthropic.com` |
| `anthropic-bedrock` | Amazon Bedrock | `aws_region` |

Set the API root, not the final request path. For example, for Ollama with a tool-capable model:

```bash
ocr config set provider ollama
ocr config set custom_providers.ollama.protocol openai
ocr config set custom_providers.ollama.url http://127.0.0.1:11434/v1
ocr config set custom_providers.ollama.model qwen3:32b
ocr config set custom_providers.ollama.api_key ollama
ocr llm test
```

### AWS Bedrock

The default `anthropic-bedrock` protocol uses AWS credentials, not an API key. Choose a model or inference profile available in your region.

| Field | Meaning |
| --- | --- |
| `providers.bedrock.aws_region` | Region whose `bedrock-runtime` host serves the request. Falls back to `AWS_REGION` or the active profile. |
| `providers.bedrock.aws_profile` | Named profile to resolve credentials from. Falls back to `AWS_PROFILE` or the ambient chain. |

<details>
<summary>AWS CLI · Bedrock</summary>

```bash
aws bedrock list-inference-profiles --region us-west-2
```

Set `BEDROCK_MODEL_ID` to the selected profile ID.

```bash
ocr config set provider bedrock
ocr config set providers.bedrock.aws_region us-west-2
ocr config set model "$BEDROCK_MODEL_ID"
```

</details>

### Using CC-Switch

- Anthropic: `ocr config set providers.anthropic.url http://127.0.0.1:15721`
- OpenAI: `ocr config set providers.openai.url http://127.0.0.1:15721/v1`

## API key from a command

For API keys, OCR uses the first configured source: `api_key` → `api_key_cmd` → the preset’s environment variable. Custom providers have no automatic environment fallback.

Only use trusted configuration files: the command runs in your shell. It must succeed within 60 seconds and print one nonempty line (up to 64 KiB). Failure stops the run rather than trying another key.

```bash
ocr config set providers.anthropic.api_key_cmd "op read op://dev/anthropic/api-key"
```

<details>
<summary>macOS · Linux</summary>

macOS

```bash
ocr config set providers.anthropic.api_key_cmd "security find-generic-password -s ocr-anthropic -w"
```

Linux

```bash
ocr config set providers.anthropic.api_key_cmd "secret-tool lookup service ocr-anthropic"
```

</details>

## Timeouts

The shorter deadline wins. Increasing `--timeout` alone will not fix `LLM request timeout`.

| Flag | Default | Description |
| --- | --- | --- |
| `--timeout` | 15 minutes | Per task, including retries. Review: 15/30/45 minutes at low/medium/high. `0` disables this deadline. |
| `timeout_sec` | 300 seconds | One model request. `0` restores the default. |
| `OCR_LLM_TIMEOUT` | — | Overrides the provider timeout, in seconds. |

```bash
ocr config set providers.openai.timeout_sec 600
```

### Retry attempts

`max_retries` limits retries per request (0–10, default 5). `0` disables retries. ChatGPT plan requests never retry. A request timeout is not retried; raise `timeout_sec` for a slow model.

```bash
ocr config set providers.openai.max_retries 1
```

### Additional retry status codes

408, 409, 429 and 5xx already qualify for retries. Add other 4xx codes only if your provider uses them for temporary failures.

`ocr config set custom_providers.gateway.retry_codes 400,403`

## Prompt limit

`max_tokens` limits input per subtask, not output or total cost. A CLI flag overrides the saved value for one run.

Without an override: `review` 200,000 tokens, `scan` 58,888.

Separate soft budgets for Review and Analysis. `0` means unlimited. Check for incomplete results.

```bash
ocr review --analysis --max-tokens-budget 100000 --analysis-max-tokens-budget 30000
```

### Review effort

`low` / `medium` / `high` · [Code Review](../review/#effort)

```bash
ocr review --effort high
```

## Send vendor-specific fields

`extra_body` takes a JSON object, `extra_headers` a comma-separated list of `key=value` pairs. Only use fields supported by your provider.

### Session affinity for prompt caching

Use `{ocr_session_key}` in either field to send a stable key for each conversation.

```bash
ocr config set providers.openai.extra_body '{"prompt_cache_key":"{ocr_session_key}"}'
```

```bash
ocr config set custom_providers.gateway.extra_headers "x-session-affinity={ocr_session_key}"
```

## `ocr config unset` {#reset-settings}

Use `providers.<name>.<field>` to reset one setting, even for custom providers. `unset custom_providers.<name>` deletes the entire entry. `unset provider` clears the active provider and model.

For `ocr config unset custom_providers.<name>`, an exact match deletes the whole entry, even if the name ends in a field such as `.timeout_sec`. If the full name matches only when ignoring case and the same path identifies a valid field on a saved provider, OCR reports ambiguity and makes no changes. A preset with no saved entry does not cause this conflict.

`timeout_sec` · `max_retries` · `retry_codes` · `extra_body` · `extra_headers`

```bash
ocr config unset providers.openai.timeout_sec
```

## Where OCR stores state

Set `OCR_HOME` to an absolute path before starting OCR. Use the same directory for configuration, review and viewer. Existing data is not migrated automatically. The GitHub PR helper requires `OCR_HOME` unset or empty.

| Field | Notes |
| --- | --- |
| `config.json` | [Model Configuration](../configuration/) |
| `rule.json` | [Review Rules](../review-rules/) |
| `sessions/` | [Session Viewer](../viewer/) |
| `raw/` | [`OCR_RAW_LOGGING`](../telemetry/#content-logging) |

`OCR_HOME` does not move project rules or npm update files. [Installation](../installation/)
