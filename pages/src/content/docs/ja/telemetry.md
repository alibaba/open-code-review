---
title: テレメトリ
---

テレメトリーは**既定で無効**です。複数のレビューの時間、トークン、エラーを集計するには OpenTelemetry を有効にします。単一の実行なら `ocr viewer` の **Token Usage** で確認できます。

## 有効化と無効化 {#enabling-telemetry}

既定のコンソール出力で一度試します。データは標準出力に書き込まれます。収集先が設定済みの場合はそこへ送信されます。

```bash
OCR_ENABLE_TELEMETRY=1 ocr review --commit HEAD
```

常に有効にするには `ocr config set telemetry.enabled true`。無効にするには環境変数も解除します。

```bash
unset OCR_ENABLE_TELEMETRY
ocr config set telemetry.enabled false
```

## OTLP コレクターに接続 {#endpoint-format}

接続先の指定に加えてテレメトリーを有効にします。HTTP にはベース URL を指定すると `/v1/traces` と `/v1/metrics` が追加されます。gRPC はパス不要です。`https://` と `host:port` は TLS、`http://` は平文です。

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

| フィールド | デフォルト | 説明 |
| --- | --- | --- |
| `telemetry.enabled` | `false` | `OCR_ENABLE_TELEMETRY=1` |
| `telemetry.exporter` | `console` | `console` / `otlp` |
| `telemetry.otlp_endpoint` | — | `OTEL_EXPORTER_OTLP_ENDPOINT` → `otlp` |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | `grpc` | `grpc` (4317) · `http/protobuf`, `http/json` (4318) |
| `OTEL_SERVICE_NAME` | `open-code-review` | `service.name` |
| `OTEL_METRICS_EXPORTER` | — | `none`：トレースのみ |

## 何がエクスポートされるか {#what-gets-exported}

`ocr.llm.tokens_used` はモデル別消費量、`ocr.review.duration_seconds` は所要時間、`ocr.llm.requests_total` は状態別の要求数です。

### Metric {#metrics}

<details>
<summary>Metric · ラベル</summary>

| Metric | 種類 | 単位 | ラベル |
| --- | --- | --- | --- |
| `ocr.review.duration_seconds` | histogram | `s` | — |
| `ocr.files_reviewed_total` | counter | — | — |
| `ocr.comments_generated_total` | counter | — | — |
| `ocr.llm.requests_total` | counter | — | `model`、`status`（`ok` / `error`） |
| `ocr.llm.request_duration_seconds` | histogram | `s` | `model` |
| `ocr.llm.tokens_used` | counter | — | `model`、`type`（現在は常に `total`） |
| `ocr.tool.calls_total` | counter | — | `tool.name`、`status`（`ok` / `error`）、`task.type`（`review` / `scan` / `analysis`） |
| `ocr.tool.execution_duration_seconds` | histogram | `s` | `tool.name`、`task.type`（`review` / `scan` / `analysis`） |

</details>

### Span {#spans}

<details>
<summary>Span · 主要な属性</summary>

| Span | 主要な属性 |
| --- | --- |
| `review.run` | `error`（実行失敗時に設定） |
| `diff.parse` | `files.changed`、`lines.inserted`、`lines.deleted` |
| `subtask.execute.group.<group-key>` | `group.label`、`group.file_count`、`lines.changed`、`lines.changed.max_file` |
| `main.loop` | `group.label`、`round` |
| `llm.request` | `llm.model`、`llm.duration_ms`、`llm.total_tokens`、`llm.status` |
| `tool.execute.<tool-name>` | `tool.name`、`tool.duration_ms`、`tool.status` |
| `event.review.started` | `file.count`、`review.count`、`repo.dir` |
| `event.review.skipped` | `reason`（`too_large` / `snapshot_size_limit` / `unchanged` / `deleted` / `no_supported_files`）、`file.count`、`too_large.count`（トークン数の上限超過）、`not_captured.count`（ワークスペースのスナップショット取得時のサイズ上限超過）、`unchanged.count` |
| `event.grouping.skipped` | `strategy`、`file.count`、`lines.changed`、`threshold.files`、`threshold.lines` |
| `event.plan.skipped` | `group.label`、`group.file_count`、`lines.changed`、`lines.changed.max_file`、`threshold`、`threshold.group` |
| `event.plan.failed` | `group.label`、`message` |
| `event.token.threshold.exceeded` | `group.label`、`tokens`、`max_tokens`、`round` |
| `event.subtask.error` | `group.label`、`error` |

</details>

### Event {#events}

<details>
<summary>event.*</summary>

| イベント | 意味 |
| --- | --- |
| `review.started` | diff がロードされた。何ファイルをレビューするか判明している。 |
| `no.files.changed` | diff の解析で 0 ファイルとなった。 |
| `review.skipped` | 選択の結果、レビュー対象が残らなかった。トークン数とスナップショットのサイズの両方で上限超過が発生した場合、`reason` では `too_large` が優先される。件数は別々に集計される。 |
| `grouping.skipped` | ローカルで分類しました。`strategy` は `bundle_all`、`per_file`、混合の場合は `local` です。単一ファイルは常に `per_file` で、端末には表示されません。 |
| `plan.skipped` | `--plan` で計画を有効にしましたが、このグループではスキップされました。 |
| `plan.failed` | plan フェーズでエラー。main ループは plan なしで実行される。 |
| `token.threshold.exceeded` | prompt token が `MAX_TOKENS`（入力の上限）の 80 % を超えた。そのグループはスキップされる。 |
| `subtask.error` | あるグループごとのサブタスクでエラー——`Error` span ステータスとして発行される。 |

</details>

## コンテンツログ {#content-logging}

テレメトリーにはモデル名、リポジトリパス、エラーが含まれますが、プロンプトや応答本文は含まれません。`telemetry.content_logging` と `OCR_CONTENT_LOGGING` は予約済みです。ローカルセッションにはコードが含まれ得ます。 [セッションビューア](../viewer/)

> 生の HTTP ログは別設定で既定は無効です。`OCR_RAW_LOGGING=1` はヘッダーをマスクしますが、再試行を含む要求と応答の本文をそのまま保存します。アクセスを制限し、調査後は変数を解除してください。

`~/.opencodereview/raw/<encoded-repo>/<session-id>.jsonl` · `OCR_HOME`

## トラブルシューティング {#troubleshooting}

トレースがない場合は有効設定、プロトコル、ポート、TLS を確認し `service.name=open-code-review` を検索します。メトリクスだけない場合は収集パイプラインと `OTEL_METRICS_EXPORTER` を確認します。

[詳細設定](../advanced-configuration/) · [OpenTelemetry](https://opentelemetry.io/docs/collector/)
