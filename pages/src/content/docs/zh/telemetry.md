---
title: 遥测
---

遥测**默认关闭**。想统计多次审查的耗时、Token 用量和错误时，再启用 OpenTelemetry。只看某次审查的用量，运行 `ocr viewer` 查看 **Token Usage** 即可。

## 开启与关闭 {#enabling-telemetry}

用默认的控制台导出方式试跑一次，数据写入标准输出。若已设置采集器地址，OCR 会改为向该地址发送数据。

```bash
OCR_ENABLE_TELEMETRY=1 ocr review --commit HEAD
```

要持续开启，运行 `ocr config set telemetry.enabled true`。关闭时也要取消环境变量覆盖：

```bash
unset OCR_ENABLE_TELEMETRY
ocr config set telemetry.enabled false
```

## 接入 OTLP 采集器 {#endpoint-format}

设置地址后还需开启遥测。HTTP 填基础地址，OCR 自动追加 `/v1/traces` 和 `/v1/metrics`；gRPC 不带路径。`https://` 和不带协议的 `host:port` 使用 TLS，`http://` 为明文。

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

| 字段 | 默认 | 说明 |
| --- | --- | --- |
| `telemetry.enabled` | `false` | `OCR_ENABLE_TELEMETRY=1` |
| `telemetry.exporter` | `console` | `console` / `otlp` |
| `telemetry.otlp_endpoint` | — | `OTEL_EXPORTER_OTLP_ENDPOINT` → `otlp` |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | `grpc` | `grpc` (4317) · `http/protobuf`, `http/json` (4318) |
| `OTEL_SERVICE_NAME` | `open-code-review` | `service.name` |
| `OTEL_METRICS_EXPORTER` | — | `none`：仅导出链路 |

## 常用指标和链路 {#what-gets-exported}

- 各模型的 Token 用量：按 `model` 汇总 `ocr.llm.tokens_used`。
- 单次审查耗时：查看 `ocr.review.duration_seconds`。
- 模型调用失败次数：按 `status` 筛选 `ocr.llm.requests_total`。

### 指标 {#metrics}

<details>
<summary>Metric · 标签</summary>

| Metric | 类型 | 单位 | 标签 |
| --- | --- | --- | --- |
| `ocr.review.duration_seconds` | histogram | `s` | — |
| `ocr.files_reviewed_total` | counter | — | — |
| `ocr.comments_generated_total` | counter | — | — |
| `ocr.llm.requests_total` | counter | — | `model`、`status`（`ok` / `error`） |
| `ocr.llm.request_duration_seconds` | histogram | `s` | `model` |
| `ocr.llm.tokens_used` | counter | — | `model`、`type`（当前总是 `total`） |
| `ocr.tool.calls_total` | counter | — | `tool.name`、`status`（`ok` / `error`）、`task.type`（`review` / `scan` / `analysis`） |
| `ocr.tool.execution_duration_seconds` | histogram | `s` | `tool.name`、`task.type`（`review` / `scan` / `analysis`） |

</details>

### 链路 {#spans}

<details>
<summary>Span · 关键属性</summary>

| Span | 关键属性 |
| --- | --- |
| `review.run` | `error`（运行失败时设置） |
| `diff.parse` | `files.changed`、`lines.inserted`、`lines.deleted` |
| `subtask.execute.group.<group-key>` | `group.label`、`group.file_count`、`lines.changed`、`lines.changed.max_file` |
| `main.loop` | `group.label`、`round` |
| `llm.request` | `llm.model`、`llm.duration_ms`、`llm.total_tokens`、`llm.status` |
| `tool.execute.<tool-name>` | `tool.name`、`tool.duration_ms`、`tool.status` |
| `event.review.started` | `file.count`、`review.count`、`repo.dir` |
| `event.review.skipped` | `reason`（`too_large` / `snapshot_size_limit` / `unchanged` / `deleted` / `no_supported_files`）、`file.count`、`too_large.count`（超过 token 上限）、`not_captured.count`（超过工作区快照捕获大小上限）、`unchanged.count` |
| `event.grouping.skipped` | `strategy`、`file.count`、`lines.changed`、`threshold.files`、`threshold.lines` |
| `event.plan.skipped` | `group.label`、`group.file_count`、`lines.changed`、`lines.changed.max_file`、`threshold`、`threshold.group` |
| `event.plan.failed` | `group.label`、`message` |
| `event.token.threshold.exceeded` | `group.label`、`tokens`、`max_tokens`、`round` |
| `event.subtask.error` | `group.label`、`error` |

</details>

### 事件 {#events}

<details>
<summary>event.*</summary>

| 事件 | 含义 |
| --- | --- |
| `review.started` | diff 已加载；我们知道将审查多少文件。 |
| `no.files.changed` | diff 解析出零文件。 |
| `review.skipped` | 筛选后没有文件可审查。如果既有文件超过 token 上限，又有文件超过快照大小上限，`reason` 优先报告 `too_large`，两类文件分别计数。 |
| `grouping.skipped` | OCR 已在本地完成分组。`strategy` 为 `bundle_all`、`per_file` 或混合分组的 `local`。单文件恒为 `per_file`，终端不打印。 |
| `plan.skipped` | 已通过 `--plan` 开启审查规划，但该组跳过了规划。 |
| `plan.failed` | 规划失败，继续审查。 |
| `token.threshold.exceeded` | prompt token > `MAX_TOKENS`（输入上限）的 80 %；该组被跳过。 |
| `subtask.error` | 子任务执行失败。 |

</details>

## 数据与隐私 {#content-logging}

遥测包含模型名、仓库路径和错误等运行信息，不附带提示词和响应正文。`telemetry.content_logging` 和 `OCR_CONTENT_LOGGING` 是保留项。本地会话文件可能包含源码。 [会话查看器](../viewer/)

> 原始 HTTP 日志独立于遥测，默认关闭。启用 `OCR_RAW_LOGGING=1` 后，敏感请求头和响应头会脱敏，但请求和响应正文原样保存，包括重试。请限制文件访问，排错后取消该变量。

`~/.opencodereview/raw/<encoded-repo>/<session-id>.jsonl` · `OCR_HOME`

## 故障排查 {#troubleshooting}

没有链路？核对开关、协议、端口和 TLS，在采集器里搜索 `service.name=open-code-review`。只有链路没有指标？检查采集器的指标管道和 `OTEL_METRICS_EXPORTER`。

[高级配置](../advanced-configuration/) · [OpenTelemetry](https://opentelemetry.io/docs/collector/)
