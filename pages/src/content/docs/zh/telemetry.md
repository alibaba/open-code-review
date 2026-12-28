---
title: 遥测
sidebar:
  order: 11
---

OCR 自带一流的 **OpenTelemetry** 支持。每次评审运行产出结构化的 span、
metric 和 event。接入 collector 后，这些数据足以回答“agent 把时间花在哪了？”、
“各模型成本如何？”、“这次运行为什么失败？”。

## 概览 {#overview}

遥测**默认关闭**。启用后，OCR 导出：

- **Span**——三个流水线级 span（`review.run`、`diff.parse`、
  `subtask.execute.group.<group-key>`）、LLM 请求 span（`llm.request`）、
  工具执行 span（`tool.execute.<tool-name>`）和决策点的短生命周期
  `event.*` span。
- **Metric**——评审时长、评审文件数、生成评论数、LLM 请求 / token / 延迟、
  工具调用 / 延迟的聚合计数与直方图。
- **Event**——span 内离散事件，如 `plan.skipped`、
  `token.threshold.exceeded`、`review.started`。

支持两种 exporter：

| Exporter | 何时使用 |
|---|---|
| `console` | 个人使用 / 调试。把 span 格式化打印到 stdout。 |
| `otlp` | 系统集成。发送到任何 OTLP 兼容 collector（Jaeger、Tempo、OTel Collector、Datadog Agent……）。 |

## 启用遥测 {#enabling-telemetry}

与 LLM 端点一样，遥测可通过持久化 config 或环境变量配置——冲突时环境变量优先。

### 配置文件方式 {#config-file-approach}

```bash
ocr config set telemetry.enabled        true
ocr config set telemetry.exporter       otlp
ocr config set telemetry.otlp_endpoint  localhost:4317
ocr config set telemetry.content_logging false
```

`~/.opencodereview/config.json` 中的结果：

```json
{
  "telemetry": {
    "enabled": true,
    "exporter": "otlp",
    "otlp_endpoint": "localhost:4317",
    "content_logging": false
  }
}
```

### 环境变量方式 {#environment-variable-approach}

```bash
export OCR_ENABLE_TELEMETRY=1
export OTEL_EXPORTER_OTLP_ENDPOINT=localhost:4317   # implies exporter=otlp
export OTEL_EXPORTER_OTLP_PROTOCOL=grpc             # default; http/protobuf and http/json
                                                    # are also supported
export OTEL_SERVICE_NAME=open-code-review-prod      # optional; default: open-code-review
# export OTEL_METRICS_EXPORTER=none                 # uncomment to export traces only
export OCR_CONTENT_LOGGING=0                        # reserved / currently a no-op (see Content logging)
```

设置 `OTEL_EXPORTER_OTLP_ENDPOINT` 也会强制 `exporter=otlp`——适合一次性的
`OTEL_EXPORTER_OTLP_ENDPOINT=… ocr review` 运行。

### 端点格式 {#endpoint-format}

端点可以写成 `host:port`，也可以带协议前缀。`http://` 使用明文传输，
`https://` 和不带前缀的 `host:port` 使用 TLS。

gRPC 的默认端口为 `4317`，HTTP 的默认端口为 `4318`。

```bash
# gRPC (default)
export OTEL_EXPORTER_OTLP_ENDPOINT=localhost:4317

# HTTP
export OTEL_EXPORTER_OTLP_PROTOCOL=http/protobuf
export OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
```

对于 HTTP 协议，端点是**基础 URL**。OCR 会在已有路径后追加各信号的路径。
例如，`http://localhost:4318` 的追踪数据会发送到 `http://localhost:4318/v1/traces`。
如果后端部署在路径前缀下，该前缀会保留。

```bash
# traces go to http://collector:3000/api/public/otel/v1/traces
export OTEL_EXPORTER_OTLP_PROTOCOL=http/protobuf
export OTEL_EXPORTER_OTLP_ENDPOINT=http://collector:3000/api/public/otel
```

gRPC 不使用 URL 路径。

## 导出什么 {#what-gets-exported}

### Span {#spans}

一次评审的 span 树示例：

```
review.run
├── diff.parse
├── event.review.started                   (decision-point event)
├── event.grouping.skipped                 (when grouping is decided locally)
├── subtask.execute.group.<group-key1>
│   ├── event.plan.skipped                 (when --plan is enabled but skipped for this group)
│   ├── event.plan.failed                  (when plan phase errored)
│   ├── event.token.threshold.exceeded     (when prompt > 80% of max_tokens)
│   ├── main.loop                          (one span per review round)
│   │   ├── llm.request
│   │   └── tool.execute.<tool-name>
│   └── event.subtask.error                (when the subtask errored)
├── subtask.execute.group.<group-key2>
└── …
```

每个被评审的**组**发出一个 `subtask.execute.group.*` span，而不是每个文件一个——
文件在评审前已按语义打包。组的 key 是该组文件路径排序后用逗号连接的结果（组内只有
一个文件时就是那一个路径）。

主评审循环中的 LLM 请求和工具执行分别产生 `llm.request` 和 `tool.execute.<tool-name>` span，
其聚合计数和延迟也记录在 metric（见下）中。决策点事件作为短生命周期的
`event.<name>` span 附着到当前 context。

每个 span 携带有用属性：

| Span | 关键属性 |
|---|---|
| `review.run` | `error`（运行失败时设置） |
| `diff.parse` | `files.changed`、`lines.inserted`、`lines.deleted` |
| `subtask.execute.group.<group-key>` | `group.label`、`group.file_count`、`lines.changed`、`lines.changed.max_file` |
| `main.loop` | `group.label`、`round` |
| `llm.request` | `llm.model`、`llm.duration_ms`、`llm.total_tokens`、`llm.status` |
| `tool.execute.<tool-name>` | `tool.name`、`tool.duration_ms`、`tool.status` |
| `event.review.started` | `file.count`、`review.count`、`repo.dir` |
| `event.review.skipped` | `reason`（`too_large` / `snapshot_size_limit` / `deleted` / `no_supported_files`）、`file.count`、`too_large.count`（超过 token 上限）、`not_captured.count`（超过工作区快照捕获大小上限） |
| `event.grouping.skipped` | `strategy`、`file.count`、`lines.changed`、`threshold.files`、`threshold.lines` |
| `event.plan.skipped` | `group.label`、`group.file_count`、`lines.changed`、`lines.changed.max_file`、`threshold`、`threshold.group` |
| `event.plan.failed` | `group.label`、`message` |
| `event.token.threshold.exceeded` | `group.label`、`tokens`、`max_tokens`、`round` |
| `event.subtask.error` | `group.label`、`error` |

### Metric {#metrics}

OCR 通过 OTel meter 记录数值 metric——计数与直方图，由 collector 在下游聚合：

| Metric | 类型 | 单位 | 标签 |
|---|---|---|---|
| `ocr.review.duration_seconds` | histogram | `s` | — |
| `ocr.files_reviewed_total` | counter | — | — |
| `ocr.comments_generated_total` | counter | — | — |
| `ocr.llm.requests_total` | counter | — | `model`、`status`（`ok` / `error`） |
| `ocr.llm.request_duration_seconds` | histogram | `s` | `model` |
| `ocr.llm.tokens_used` | counter | — | `model`、`type`（当前总是 `total`） |
| `ocr.tool.calls_total` | counter | — | `tool.name`、`status`（`ok` / `error`） |
| `ocr.tool.execution_duration_seconds` | histogram | `s` | `tool.name` |

### Event {#events}

事件在决策点作为短生命周期的 `event.<name>` span 触发。完整列表：

| 事件 | 含义 |
|---|---|
| `review.started` | diff 已加载；我们知道将评审多少文件。 |
| `no.files.changed` | diff 解析出零文件。 |
| `review.skipped` | 筛选后没有文件可评审。如果既有文件超过 token 上限，又有文件超过快照大小上限，`reason` 优先报告 `too_large`，两类文件分别计数。 |
| `grouping.skipped` | OCR 已在本地完成分组。`strategy` 为 `bundle_all`、`per_file` 或混合分组的 `local`。单文件恒为 `per_file`，终端不打印。 |
| `plan.skipped` | 已通过 `--plan` 开启评审规划，但该组跳过了规划。 |
| `plan.failed` | plan 阶段出错；main 循环无 plan 运行。 |
| `token.threshold.exceeded` | prompt token > `MAX_TOKENS`（输入上限）的 80 %；该组被跳过。 |
| `subtask.error` | 某 per-group 子任务出错——以 `Error` span 状态发出。 |

借此可在用户察觉之前，及早发现评审质量退化并告警。

## 内容日志 {#content-logging}

遥测导出 LLM 流量的**形状**（计数、时长、状态），但**绝不**导出实际 prompt 或
响应。OCR 不尝试把 LLM 消息内容附加到 span 或 event——离开进程的数据仅限于上面
记录的 metric / event schema，别无其他。

`content_logging` config key（和 `OCR_CONTENT_LOGGING=1` 环境覆盖）已接入配置层，
但目前**不**控制任何发出 prompt 内容的代码路径。请将该标志视为保留位。

如需检查发给 LLM 或从 LLM 返回的内容，使用[会话查看器](../viewer/)读取的本地
JSONL 转录。它们完全存在于 `~/.opencodereview/` 下的磁盘上，绝不发往 collector。

设置 `OCR_RAW_LOGGING=1` 后，每次向 LLM 发起 HTTP 请求都会写入一条 JSONL 记录，SDK 重试也逐次记录。
文件位于 OCR 存储目录（默认 `~/.opencodereview`）下的 `raw/<encoded-repo>/<session-id>.jsonl`。
采集器只需监听 `raw/*/*.jsonl`，也能收到 `ocr review --analysis` 的分析请求。
按 `task_type` 筛选：`analysis_task` 是分析主请求，`main_task` 是评审主请求；两者的上下文压缩请求均为 `memory_compression_task`。

原始日志默认关闭。
如果开启流式输出，抓取会先将整个响应体读完再交给后续处理。
抓取对请求头和响应头做了脱敏，但请求与响应体按原样记录。

## 配方 {#recipes}

### 本地调试用 console exporter {#console-exporter-for-local-debugging}

```bash
ocr config set telemetry.enabled true
ocr config set telemetry.exporter console
ocr review --commit HEAD
```

span 以人类可读形式打印到 stdout。可通过管道传给 `less` 查看长运行输出。

### OTel Collector + Tempo + Prometheus {#otel-collector-with-tempo-prometheus}

```yaml
# otel-collector-config.yaml
receivers:
  otlp:
    protocols: { grpc: { endpoint: 0.0.0.0:4317 } }

exporters:
  otlp/tempo:
    endpoint: tempo:4317
    tls: { insecure: true }
  prometheus:
    endpoint: 0.0.0.0:9464

service:
  pipelines:
    traces:  { receivers: [otlp], exporters: [otlp/tempo] }
    metrics: { receivers: [otlp], exporters: [prometheus] }
```

然后在 shell 中：

```bash
export OCR_ENABLE_TELEMETRY=1
export OTEL_EXPORTER_OTLP_ENDPOINT=localhost:4317
ocr review --from main --to feature/branch
```

打开 Tempo → 按 `service.name=open-code-review` 搜索 → 点击任意 trace 看完整
span 树。

### Datadog {#datadog}

Datadog Agent 的 OTLP receiver 默认使用 OTLP/gRPC：

```bash
export OCR_ENABLE_TELEMETRY=1
export OTEL_EXPORTER_OTLP_ENDPOINT=localhost:4317
export OTEL_SERVICE_NAME=open-code-review
```

span 以该 service name 出现在 APM 下；LLM metric 带上述标签出现在 Metrics 下。

### CI 运行，结果进入仪表盘 {#ci-run-results-in-your-dashboard}

在流水线步骤中注入环境变量：

```yaml
- name: Code review
  env:
    OCR_LLM_URL: ${{ secrets.OCR_LLM_URL }}
    OCR_LLM_TOKEN: ${{ secrets.OCR_LLM_TOKEN }}
    OCR_LLM_MODEL: claude-opus-4-6
    OCR_ENABLE_TELEMETRY: "1"
    OTEL_EXPORTER_OTLP_ENDPOINT: ${{ vars.OTEL_COLLECTOR_URL }}
    OTEL_SERVICE_NAME: open-code-review-ci
  run: ocr review --from origin/main --to HEAD --audience agent
```

`OTEL_SERVICE_NAME` 可把 CI trace 与人工开发运行的 trace 区分开。

## 解析优先级 {#resolution-priority}

OCR 构建最终遥测配置时：

1. 默认（`enabled=false`、`exporter=console`、无 endpoint）。
2. `~/.opencodereview/config.json` 的 `telemetry.*` key。
3. 环境变量（最高优先级，**覆盖**文件）。

因此你可以在 config 中保留 `telemetry.enabled=false`，按运行用
`OCR_ENABLE_TELEMETRY=1` 开启。

## 采样与开销 {#sampling-and-overhead}

OCR 导出**一切**。没有采样配置；OTel 的采样是 collector 的责任。对一次典型评审
运行：

- 1 个 `review.run` span + 1 个 `diff.parse` span + 每个被评审组 1 个
  `subtask.execute.group.<group-key>` span（外加其 `plan.execute` / `main.loop` /
  `review_filter.execute` 子 span）+ 每个决策点事件 1 个短生命周期的 `event.*` span，
  以及 `llm.request` 和 `tool.execute.<tool-name>` span。
- span 总数取决于被评审的组、评审轮数、LLM 请求数和工具执行数，而不只取决于文件数。

导出是**批量且异步**的——遥测不阻塞评审循环。若 collector 不可达，OCR 记录警告
并继续；评审仍会产出正常输出。

## 故障排查 {#troubleshooting}

| 症状 | 可能原因 |
|---|---|
| 什么都没导出 | `OCR_ENABLE_TELEMETRY` / `telemetry.enabled` 未设置。默认**关闭**。 |
| OTLP 本地可用，生产失败 | OCR 当前仅实现 OTLP/gRPC——`OTEL_EXPORTER_OTLP_PROTOCOL=http/protobuf`（或 `http/json`）被接受但未接入，切换也无济于事。请验证 endpoint 以及 collector 是否在监听 gRPC。 |
| span 显示但无 metric | 一些 collector 默认只启用 traces pipeline；在配置中加 `metrics` pipeline。 |
| span 中缺 prompt | OCR 绝不把 prompt 内容附加到遥测——见[内容日志](#content-logging)。改用[会话查看器](../viewer/)检查转录。 |

## 另见 {#see-also}

- [配置](../configuration/)——`telemetry.*` 命名空间的完整 key 参考。
- [架构](../architecture/)——每个 span 实际度量什么。
- [OpenTelemetry 文档](https://opentelemetry.io/docs/)——collector 设置与 exporter。
