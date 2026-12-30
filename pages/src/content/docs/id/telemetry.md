---
title: Telemetri
---

Telemetri **nonaktif secara bawaan**. Aktifkan OpenTelemetry untuk melacak durasi, token, dan galat beberapa tinjauan. Untuk satu tinjauan, lihat **Token Usage** di `ocr viewer`.

## Aktifkan dan nonaktifkan {#enabling-telemetry}

Coba satu proses dengan pengekspor konsol bawaan yang menulis ke stdout. Jika alamat kolektor sudah diatur, data dikirim ke sana.

```bash
OCR_ENABLE_TELEMETRY=1 ocr review --commit HEAD
```

Untuk mengaktifkan secara permanen jalankan `ocr config set telemetry.enabled true`. Saat menonaktifkan, hapus juga variabel lingkungan:

```bash
unset OCR_ENABLE_TELEMETRY
ocr config set telemetry.enabled false
```

## Hubungkan kolektor OTLP {#endpoint-format}

Atur alamat dan aktifkan telemetri. Untuk HTTP masukkan URL dasar. OCR menambahkan `/v1/traces` dan `/v1/metrics`. Untuk gRPC jangan sertakan jalur. `https://` dan `host:port` memakai TLS, `http://` tidak.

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

| Kolom | Default | Keterangan |
| --- | --- | --- |
| `telemetry.enabled` | `false` | `OCR_ENABLE_TELEMETRY=1` |
| `telemetry.exporter` | `console` | `console` / `otlp` |
| `telemetry.otlp_endpoint` | — | `OTEL_EXPORTER_OTLP_ENDPOINT` → `otlp` |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | `grpc` | `grpc` (4317) · `http/protobuf`, `http/json` (4318) |
| `OTEL_SERVICE_NAME` | `open-code-review` | `service.name` |
| `OTEL_METRICS_EXPORTER` | — | `none`: hanya jejak |

## Data yang diekspor {#what-gets-exported}

Gunakan `ocr.llm.tokens_used` per model untuk penggunaan, `ocr.review.duration_seconds` untuk durasi, dan `ocr.llm.requests_total` per status untuk kegagalan.

### Metrik {#metrics}

<details>
<summary>Metric · Label</summary>

| Metrik | Jenis | Satuan | Label |
| --- | --- | --- | --- |
| `ocr.review.duration_seconds` | histogram | `s` | — |
| `ocr.files_reviewed_total` | penghitung | — | — |
| `ocr.comments_generated_total` | penghitung | — | — |
| `ocr.llm.requests_total` | penghitung | — | `model`, `status` (`ok` / `error`) |
| `ocr.llm.request_duration_seconds` | histogram | `s` | `model` |
| `ocr.llm.tokens_used` | penghitung | — | `model`, `type` (saat ini selalu `total`) |
| `ocr.tool.calls_total` | penghitung | — | `tool.name`, `status` (`ok` / `error`), `task.type` (`review` / `scan` / `analysis`) |
| `ocr.tool.execution_duration_seconds` | histogram | `s` | `tool.name`, `task.type` (`review` / `scan` / `analysis`) |

</details>

### Span {#spans}

<details>
<summary>Span · Atribut utama</summary>

| Span | Atribut utama |
| --- | --- |
| `review.run` | `error` (ditetapkan jika peninjauan gagal) |
| `diff.parse` | `files.changed`, `lines.inserted`, `lines.deleted` |
| `subtask.execute.group.<group-key>` | `group.label`, `group.file_count`, `lines.changed`, `lines.changed.max_file` |
| `main.loop` | `group.label`, `round` |
| `llm.request` | `llm.model`, `llm.duration_ms`, `llm.total_tokens`, `llm.status` |
| `tool.execute.<tool-name>` | `tool.name`, `tool.duration_ms`, `tool.status` |
| `event.review.started` | `file.count`, `review.count`, `repo.dir` |
| `event.review.skipped` | `reason` (`invalid_utf8` / `too_large` / `snapshot_size_limit` / `unchanged` / `deleted` / `no_supported_files`), `file.count`, `invalid_utf8.count`, `too_large.count` (batas token), `not_captured.count` (batas ukuran cuplikan ruang kerja), `unchanged.count` |
| `event.grouping.skipped` | `strategy`, `file.count`, `lines.changed`, `threshold.files`, `threshold.lines` |
| `event.plan.skipped` | `group.label`, `group.file_count`, `lines.changed`, `lines.changed.max_file`, `threshold`, `threshold.group` |
| `event.plan.failed` | `group.label`, `message` |
| `event.token.threshold.exceeded` | `group.label`, `tokens`, `max_tokens`, `round` |
| `event.subtask.error` | `group.label`, `error` |

</details>

### Peristiwa {#events}

<details>
<summary>event.*</summary>

| Peristiwa | Arti |
| --- | --- |
| `review.started` | Diff telah dimuat dan jumlah berkas yang akan ditinjau sudah diketahui. |
| `no.files.changed` | Diff tidak memuat perubahan berkas. |
| `review.skipped` | Tidak ada berkas yang lolos seleksi. Jika batas token dan batas ukuran cuplikan sama-sama terlampaui, alasan yang dicatat adalah batas token. Jumlah berkas untuk kedua kondisi tetap dicatat secara terpisah. |
| `grouping.skipped` | OCR mengelompokkan berkas secara lokal. Nilai `strategy` adalah `bundle_all`, `per_file`, atau `local` untuk kelompok campuran. Satu berkas selalu memakai `per_file` tanpa pesan di terminal. |
| `plan.skipped` | Perencanaan diaktifkan dengan `--plan`, tetapi dilewati untuk grup ini. |
| `plan.failed` | Tahap perencanaan gagal dan loop utama berjalan tanpa rencana. |
| `token.threshold.exceeded` | Jumlah token prompt lebih dari 80% `MAX_TOKENS` (batas masukan), sehingga kelompok dilewati. |
| `subtask.error` | Subtugas sebuah kelompok gagal. Peristiwa dicatat dengan status span `Error`. |

</details>

## Pencatatan isi {#content-logging}

Telemetri mencakup nama model, jalur repositori, dan kesalahan, tetapi tidak memuat isi prompt atau respons. Berkas sesi lokal dapat berisi kode sumber. [Penampil Sesi](../viewer/)

> Log HTTP mentah terpisah dan nonaktif secara bawaan. `OCR_RAW_LOGGING=1` menyamarkan header tetapi menyimpan isi permintaan dan respons apa adanya, termasuk percobaan ulang. Batasi akses dan hapus variabel setelah debug.

`~/.opencodereview/raw/<encoded-repo>/<session-id>.jsonl` · `OCR_HOME`

## Pemecahan masalah {#troubleshooting}

Tidak ada jejak? Periksa aktivasi, protokol, port, dan TLS. Cari `service.name=open-code-review` di kolektor. Tidak ada metrik? Periksa alur metrik dan `OTEL_METRICS_EXPORTER`.

[Konfigurasi Lanjutan](../advanced-configuration/) · [OpenTelemetry](https://opentelemetry.io/docs/collector/)
