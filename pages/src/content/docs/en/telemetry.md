---
title: Telemetry
---

Telemetry is **off by default**. Enable OpenTelemetry to track review time, token use and errors across runs. For a single review, open `ocr viewer` and check **Token Usage** instead.

## Turn telemetry on or off {#enabling-telemetry}

Try one run with the default console exporter. It writes to stdout. If a collector endpoint is already set, OCR uses it instead.

```bash
OCR_ENABLE_TELEMETRY=1 ocr review --commit HEAD
```

Save your preference with `ocr config set telemetry.enabled true`. To turn it off, remove the environment override as well:

```bash
unset OCR_ENABLE_TELEMETRY
ocr config set telemetry.enabled false
```

## Connect an OTLP collector {#endpoint-format}

Set the endpoint **and** enable telemetry. For HTTP, supply the base URL. OCR appends `/v1/traces` and `/v1/metrics`. For gRPC omit the path. `https://` and bare `host:port` use TLS; `http://` is unencrypted.

```bash
export OCR_ENABLE_TELEMETRY=1
export OTEL_SERVICE_NAME=open-code-review
export OTEL_EXPORTER_OTLP_PROTOCOL=http/protobuf
export OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
ocr review --commit HEAD
```

<details>
<summary>OTLP/gRPC</summary>

```bash
export OCR_ENABLE_TELEMETRY=1
export OTEL_SERVICE_NAME=open-code-review
export OTEL_EXPORTER_OTLP_PROTOCOL=grpc
export OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4317
ocr review --commit HEAD
```

</details>

| Field | Default | Notes |
| --- | --- | --- |
| `telemetry.enabled` | `false` | `OCR_ENABLE_TELEMETRY=1` |
| `telemetry.exporter` | `console` | `console` / `otlp` |
| `telemetry.otlp_endpoint` | — | `OTEL_EXPORTER_OTLP_ENDPOINT` → `otlp` |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | `grpc` | `grpc` (4317) · `http/protobuf`, `http/json` (4318) |
| `OTEL_SERVICE_NAME` | `open-code-review` | `service.name` |
| `OTEL_METRICS_EXPORTER` | — | `none`: traces only |

## What gets exported {#what-gets-exported}

Use `ocr.llm.tokens_used` by model for usage, `ocr.review.duration_seconds` for elapsed time, and `ocr.llm.requests_total` by status for failed requests.

### Metrics {#metrics}

<details>
<summary>Metric · Labels</summary>

| Metric | Type | Unit | Labels |
| --- | --- | --- | --- |
| `ocr.review.duration_seconds` | histogram | `s` | — |
| `ocr.files_reviewed_total` | counter | — | — |
| `ocr.comments_generated_total` | counter | — | — |
| `ocr.llm.requests_total` | counter | — | `model`, `status` (`ok` / `error`) |
| `ocr.llm.request_duration_seconds` | histogram | `s` | `model` |
| `ocr.llm.tokens_used` | counter | — | `model`, `type` (currently always `total`) |
| `ocr.tool.calls_total` | counter | — | `tool.name`, `status` (`ok` / `error`), `task.type` (`review` / `scan` / `analysis`) |
| `ocr.tool.execution_duration_seconds` | histogram | `s` | `tool.name`, `task.type` (`review` / `scan` / `analysis`) |

</details>

### Spans {#spans}

<details>
<summary>Span · Key attributes</summary>

| Span | Key attributes |
| --- | --- |
| `review.run` | `error` (set when the run failed) |
| `diff.parse` | `files.changed`, `lines.inserted`, `lines.deleted` |
| `subtask.execute.group.<group-key>` | `group.label`, `group.file_count`, `lines.changed`, `lines.changed.max_file` |
| `main.loop` | `group.label`, `round` |
| `llm.request` | `llm.model`, `llm.duration_ms`, `llm.total_tokens`, `llm.status` |
| `tool.execute.<tool-name>` | `tool.name`, `tool.duration_ms`, `tool.status` |
| `event.review.started` | `file.count`, `review.count`, `repo.dir` |
| `event.review.skipped` | `reason` (`too_large` / `snapshot_size_limit` / `unchanged` / `deleted` / `no_supported_files`), `file.count`, `too_large.count` (token ceiling), `not_captured.count` (workspace capture ceiling), `unchanged.count` |
| `event.grouping.skipped` | `strategy`, `file.count`, `lines.changed`, `threshold.files`, `threshold.lines` |
| `event.plan.skipped` | `group.label`, `group.file_count`, `lines.changed`, `lines.changed.max_file`, `threshold`, `threshold.group` |
| `event.plan.failed` | `group.label`, `message` |
| `event.token.threshold.exceeded` | `group.label`, `tokens`, `max_tokens`, `round` |
| `event.subtask.error` | `group.label`, `error` |

</details>

### Events {#events}

<details>
<summary>event.*</summary>

| Event | Meaning |
| --- | --- |
| `review.started` | Diffs loaded; we know how many files we'll review. |
| `no.files.changed` | The diff resolved to zero files. |
| `review.skipped` | Selection left nothing to review. A token-limit skip takes precedence over a snapshot-size skip when both occur; the counts remain separate. |
| `grouping.skipped` | OCR grouped the files locally. `strategy` is `bundle_all`, `per_file` or `local` for a mixed partition. A single file always reports `per_file` without a terminal message. |
| `plan.skipped` | Planning was enabled with `--plan` but skipped for this group. |
| `plan.failed` | The plan phase errored; main loop ran without a plan. |
| `token.threshold.exceeded` | Prompt tokens > 80 % of `MAX_TOKENS` (the input ceiling); group skipped. |
| `subtask.error` | A per-group subtask errored — emitted with `Error` span status. |

</details>

## Content logging {#content-logging}

Telemetry includes operational metadata such as model names, repository paths and errors, not prompt and response bodies. `telemetry.content_logging` and `OCR_CONTENT_LOGGING` are reserved. Local session files can contain code. [Session Viewer](../viewer/)

> Raw HTTP logging is separate and off by default. `OCR_RAW_LOGGING=1` redacts headers but saves request and response bodies unchanged, including retries. Protect these files and unset the variable after debugging.

`~/.opencodereview/raw/<encoded-repo>/<session-id>.jsonl` · `OCR_HOME`

## Troubleshooting {#troubleshooting}

No traces? Check the enable switch, protocol, port and TLS. Search the collector for `service.name=open-code-review`. Traces but no metrics? Enable a metrics pipeline and check `OTEL_METRICS_EXPORTER`.

[Advanced Configuration](../advanced-configuration/) · [OpenTelemetry](https://opentelemetry.io/docs/collector/)
