---
title: Telemetri
---

Telemetri **varsayılan olarak kapalıdır**. Birden çok incelemede süreyi, token kullanımını ve hataları izlemek için OpenTelemetry kullanın. Tek inceleme için `ocr viewer` içinde **Token Usage** bölümüne bakın.

## Açma ve kapatma {#enabling-telemetry}

Varsayılan konsol dışa aktarıcısı stdout’a yazar. Toplayıcı adresi ayarlanmışsa veriler o adrese gönderilir.

```bash
OCR_ENABLE_TELEMETRY=1 ocr review --commit HEAD
```

Sürekli açmak için `ocr config set telemetry.enabled true` kullanın. Kapatırken ortam değişkenini de kaldırın:

```bash
unset OCR_ENABLE_TELEMETRY
ocr config set telemetry.enabled false
```

## OTLP toplayıcısına bağlanın {#endpoint-format}

Adresi ayarlayıp telemetriyi açın. HTTP temel adresine `/v1/traces` ve `/v1/metrics` eklenir. gRPC için yol belirtmeyin. `https://` ve `host:port` TLS kullanır, `http://` şifresizdir.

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

| Alan | Varsayılan | Açıklama |
| --- | --- | --- |
| `telemetry.enabled` | `false` | `OCR_ENABLE_TELEMETRY=1` |
| `telemetry.exporter` | `console` | `console` / `otlp` |
| `telemetry.otlp_endpoint` | — | `OTEL_EXPORTER_OTLP_ENDPOINT` → `otlp` |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | `grpc` | `grpc` (4317) · `http/protobuf`, `http/json` (4318) |
| `OTEL_SERVICE_NAME` | `open-code-review` | `service.name` |
| `OTEL_METRICS_EXPORTER` | — | `none`: yalnızca izler |

## Dışa aktarılan veriler {#what-gets-exported}

Model tüketimi için `ocr.llm.tokens_used`, süre için `ocr.review.duration_seconds`, durum bazında istekler için `ocr.llm.requests_total` kullanın.

### Metrikler {#metrics}

<details>
<summary>Metric · Etiketler</summary>

| Metrik | Tür | Birim | Etiketler |
| --- | --- | --- | --- |
| `ocr.review.duration_seconds` | histogram | `s` | — |
| `ocr.files_reviewed_total` | sayaç | — | — |
| `ocr.comments_generated_total` | sayaç | — | — |
| `ocr.llm.requests_total` | sayaç | — | `model`, `status` (`ok` / `error`) |
| `ocr.llm.request_duration_seconds` | histogram | `s` | `model` |
| `ocr.llm.tokens_used` | sayaç | — | `model`, `type` (şu anda her zaman `total`) |
| `ocr.tool.calls_total` | sayaç | — | `tool.name`, `status` (`ok` / `error`), `task.type` (`review` / `scan` / `analysis`) |
| `ocr.tool.execution_duration_seconds` | histogram | `s` | `tool.name`, `task.type` (`review` / `scan` / `analysis`) |

</details>

### Span'ler {#spans}

<details>
<summary>Span · Temel öznitelikler</summary>

| Span | Temel öznitelikler |
| --- | --- |
| `review.run` | `error` (çalıştırma başarısızsa ayarlanır) |
| `diff.parse` | `files.changed`, `lines.inserted`, `lines.deleted` |
| `subtask.execute.group.<group-key>` | `group.label`, `group.file_count`, `lines.changed`, `lines.changed.max_file` |
| `main.loop` | `group.label`, `round` |
| `llm.request` | `llm.model`, `llm.duration_ms`, `llm.total_tokens`, `llm.status` |
| `tool.execute.<tool-name>` | `tool.name`, `tool.duration_ms`, `tool.status` |
| `event.review.started` | `file.count`, `review.count`, `repo.dir` |
| `event.review.skipped` | `reason` (`too_large` / `snapshot_size_limit` / `unchanged` / `deleted` / `no_supported_files`), `file.count`, `too_large.count` (token sınırı), `not_captured.count` (çalışma alanının anlık görüntüsü alınırken uygulanan dosya boyutu sınırı), `unchanged.count` |
| `event.grouping.skipped` | `strategy`, `file.count`, `lines.changed`, `threshold.files`, `threshold.lines` |
| `event.plan.skipped` | `group.label`, `group.file_count`, `lines.changed`, `lines.changed.max_file`, `threshold`, `threshold.group` |
| `event.plan.failed` | `group.label`, `message` |
| `event.token.threshold.exceeded` | `group.label`, `tokens`, `max_tokens`, `round` |
| `event.subtask.error` | `group.label`, `error` |

</details>

### Olaylar {#events}

<details>
<summary>event.*</summary>

| Olay | Anlam |
| --- | --- |
| `review.started` | Farklar yüklendi; incelenecek dosya sayısı belli. |
| `no.files.changed` | Fark sıfır dosya içeriyor. |
| `review.skipped` | Seçimden sonra incelenecek dosya kalmadı. Hem token sınırı hem de anlık görüntü boyutu sınırı nedeniyle dosyalar atlandıysa `reason` alanında `too_large` önceliklidir. İki neden için ayrı sayaçlar tutulur. |
| `grouping.skipped` | OCR grupları yerel olarak belirledi. `strategy` değeri `bundle_all`, `per_file` veya karma gruplar için `local` olur. Tek dosya her zaman `per_file` olur ve terminale yazılmaz. |
| `plan.skipped` | Planlama `--plan` ile etkinleştirildi ancak bu grup için atlandı. |
| `plan.failed` | Plan aşaması hata verdi; ana döngü plansız çalıştı. |
| `token.threshold.exceeded` | İstem token sayısı, girdi tavanı `MAX_TOKENS` değerinin %80'ini aştı; grup atlandı. |
| `subtask.error` | Grup alt görevi hata verdi; `Error` span durumuyla yayımlanır. |

</details>

## İçerik kaydı {#content-logging}

Telemetri model adlarını, depo yollarını ve hataları içerir; istem ve yanıt gövdelerini içermez. `telemetry.content_logging` ve `OCR_CONTENT_LOGGING` ayrılmıştır. Yerel oturumlar kod içerebilir. [Oturum görüntüleyicisi](../viewer/)

> Ham HTTP kaydı ayrıdır ve varsayılan olarak kapalıdır. `OCR_RAW_LOGGING=1` başlıkları maskeler ancak tekrarlar dahil tüm istek ve yanıt gövdelerini olduğu gibi kaydeder. Erişimi kısıtlayın ve hata ayıklamadan sonra değişkeni kaldırın.

`~/.opencodereview/raw/<encoded-repo>/<session-id>.jsonl` · `OCR_HOME`

## Sorun giderme {#troubleshooting}

İz yoksa ayarı, protokolü, portu ve TLS’yi kontrol edip `service.name=open-code-review` arayın. Yalnız metrikler eksikse metrik hattını ve `OTEL_METRICS_EXPORTER` değerini kontrol edin.

[Gelişmiş ayarlar](../advanced-configuration/) · [OpenTelemetry](https://opentelemetry.io/docs/collector/)
