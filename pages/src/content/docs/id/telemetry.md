---
title: Telemetri
sidebar:
  order: 11
---

OCR mendukung **OpenTelemetry** secara langsung. Setiap peninjauan menghasilkan span, metrik, dan peristiwa terstruktur. Jika diteruskan ke kolektor, data ini membantu Anda mengetahui bagian mana yang paling banyak menyita waktu agen, berapa biaya penggunaan setiap model, dan mengapa peninjauan gagal.

## Gambaran umum {#overview}

Telemetri **nonaktif secara default**. Setelah diaktifkan, OCR mengekspor:

- **Span** — tiga span pada tingkat alur pemrosesan (`review.run`, `diff.parse`,
  `subtask.execute.group.<group-key>`), span permintaan LLM (`llm.request`),
  span eksekusi alat (`tool.execute.<tool-name>`), dan span `event.*`
  berdurasi singkat pada titik pengambilan keputusan.
- **Metrik** — agregat jumlah dan histogram yang mencakup durasi peninjauan,
  jumlah berkas yang ditinjau dan komentar yang dihasilkan, penggunaan token,
  jumlah dan latensi permintaan LLM, serta jumlah dan latensi pemanggilan alat.
- **Peristiwa** — peristiwa tersendiri di dalam span seperti `plan.skipped`,
  `token.threshold.exceeded`, dan `review.started`.

Tersedia dua eksportir:

| Eksportir | Kapan digunakan |
|---|---|
| `console` | Untuk penggunaan pribadi atau debugging. Menampilkan span dalam format yang mudah dibaca melalui stdout. |
| `otlp` | Untuk integrasi sistem. Mengirim data ke kolektor yang kompatibel dengan OTLP, seperti Jaeger, Tempo, OTel Collector, dan Datadog Agent. |

## Mengaktifkan telemetri {#enabling-telemetry}

Seperti endpoint LLM, telemetri dapat diatur melalui konfigurasi permanen atau variabel lingkungan. Jika keduanya ditetapkan, variabel lingkungan diutamakan.

### Melalui berkas konfigurasi {#config-file-approach}

```bash
ocr config set telemetry.enabled        true
ocr config set telemetry.exporter       otlp
ocr config set telemetry.otlp_endpoint  localhost:4317
ocr config set telemetry.content_logging false
```

Hasilnya di `~/.opencodereview/config.json`:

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

### Melalui variabel lingkungan {#environment-variable-approach}

```bash
export OCR_ENABLE_TELEMETRY=1
export OTEL_EXPORTER_OTLP_ENDPOINT=localhost:4317   # implies exporter=otlp
export OTEL_EXPORTER_OTLP_PROTOCOL=grpc             # default; http/protobuf and http/json
                                                    # are also supported
export OTEL_SERVICE_NAME=open-code-review-prod      # optional; default: open-code-review
export OCR_CONTENT_LOGGING=0                        # reserved / currently a no-op (see Content logging)
```

Menetapkan `OTEL_EXPORTER_OTLP_ENDPOINT` juga memaksa penggunaan `exporter=otlp`. Ini berguna saat menjalankan `OTEL_EXPORTER_OTLP_ENDPOINT=… ocr review` satu kali.

### Format endpoint {#endpoint-format}

Endpoint dapat berupa `host:port` saja atau menyertakan skema. Skema menentukan keamanan transport: `http://` menggunakan teks biasa, sedangkan `https://` menggunakan TLS. Bentuk `host:port` tanpa skema menggunakan TLS.

Port default bergantung pada protokol, yaitu `4317` untuk gRPC dan `4318` untuk HTTP:

```bash
# gRPC (default)
export OTEL_EXPORTER_OTLP_ENDPOINT=localhost:4317

# HTTP
export OTEL_EXPORTER_OTLP_PROTOCOL=http/protobuf
export OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
```

Untuk protokol HTTP, endpoint adalah **URL dasar** yang ditambahi path untuk setiap jenis sinyal. Sebagai contoh, `http://localhost:4318` mengirim trace ke `http://localhost:4318/v1/traces`. Path dasar tetap dipertahankan agar kompatibel dengan backend yang dilayani di bawah prefiks tertentu:

```bash
# traces go to http://collector:3000/api/public/otel/v1/traces
export OTEL_EXPORTER_OTLP_PROTOCOL=http/protobuf
export OTEL_EXPORTER_OTLP_ENDPOINT=http://collector:3000/api/public/otel
```

gRPC tidak memiliki path URL, sehingga aturan ini hanya berlaku untuk protokol HTTP.

## Data yang diekspor {#what-gets-exported}

### Span {#spans}

Contoh pohon span dari satu peninjauan:

```
review.run
├── diff.parse
├── event.review.started                   (decision-point event)
├── event.grouping.skipped                 (when the change set is below the grouping thresholds)
├── subtask.execute.group.<group-key1>
│   ├── event.plan.skipped                 (when changes are below both thresholds)
│   ├── event.plan.failed                  (when plan phase errored)
│   ├── event.token.threshold.exceeded     (when prompt > 80% of max_tokens)
│   ├── main.loop                          (one span per review round)
│   │   ├── llm.request
│   │   └── tool.execute.<tool-name>
│   └── event.subtask.error                (when the subtask errored)
├── subtask.execute.group.<group-key2>
└── …
```

Satu span `subtask.execute.group.*` dihasilkan untuk setiap **kelompok** yang ditinjau. Sebelum peninjauan, berkas dikelompokkan berdasarkan keterkaitan semantik. Kunci kelompok terdiri dari path berkas yang diurutkan dan dipisahkan dengan koma, atau satu path jika kelompok hanya memuat satu berkas.

Loop peninjauan utama merekam permintaan LLM sebagai span `llm.request` dan eksekusi alat sebagai span `tool.execute.<tool-name>`. Jumlah dan latensi keseluruhannya juga direkam sebagai metrik (lihat bagian berikutnya). Pada titik pengambilan keputusan, peristiwa muncul sebagai span `event.<name>` berdurasi singkat, yang ditautkan ke konteks saat itu.

Setiap span memuat atribut berikut:

| Span | Atribut utama |
|---|---|
| `review.run` | `error` (ditetapkan jika peninjauan gagal) |
| `diff.parse` | `files.changed`, `lines.inserted`, `lines.deleted` |
| `subtask.execute.group.<group-key>` | `group.label`, `group.file_count`, `lines.changed`, `lines.changed.max_file` |
| `main.loop` | `group.label`, `round` |
| `llm.request` | `llm.model`, `llm.duration_ms`, `llm.total_tokens`, `llm.status` |
| `tool.execute.<tool-name>` | `tool.name`, `tool.duration_ms`, `tool.status` |
| `event.review.started` | `file.count`, `review.count`, `repo.dir` |
| `event.review.skipped` | `reason` (`too_large` / `snapshot_size_limit` / `deleted` / `no_supported_files`), `file.count`, `too_large.count` (batas token), `not_captured.count` (batas ukuran cuplikan ruang kerja) |
| `event.grouping.skipped` | `strategy`, `file.count`, `lines.changed`, `threshold.files`, `threshold.lines` |
| `event.plan.skipped` | `group.label`, `group.file_count`, `lines.changed`, `lines.changed.max_file`, `threshold`, `threshold.group` |
| `event.plan.failed` | `group.label`, `message` |
| `event.token.threshold.exceeded` | `group.label`, `tokens`, `max_tokens`, `round` |
| `event.subtask.error` | `group.label`, `error` |

### Metrik {#metrics}

OCR merekam metrik numerik melalui meter OTel. Kolektor kemudian mengagregasi penghitung dan histogram tersebut:

| Metrik | Jenis | Satuan | Label |
|---|---|---|---|
| `ocr.review.duration_seconds` | histogram | `s` | — |
| `ocr.files_reviewed_total` | penghitung | — | — |
| `ocr.comments_generated_total` | penghitung | — | — |
| `ocr.llm.requests_total` | penghitung | — | `model`, `status` (`ok` / `error`) |
| `ocr.llm.request_duration_seconds` | histogram | `s` | `model` |
| `ocr.llm.tokens_used` | penghitung | — | `model`, `type` (saat ini selalu `total`) |
| `ocr.tool.calls_total` | penghitung | — | `tool.name`, `status` (`ok` / `error`) |
| `ocr.tool.execution_duration_seconds` | histogram | `s` | `tool.name` |

### Peristiwa {#events}

Pada titik pengambilan keputusan, peristiwa dicatat sebagai span `event.<name>` berdurasi singkat. Berikut daftar lengkapnya:

| Peristiwa | Arti |
|---|---|
| `review.started` | Diff telah dimuat dan jumlah berkas yang akan ditinjau sudah diketahui. |
| `no.files.changed` | Diff tidak memuat perubahan berkas. |
| `review.skipped` | Tidak ada berkas yang lolos seleksi. Jika batas token dan batas ukuran cuplikan sama-sama terlampaui, alasan yang dicatat adalah batas token. Jumlah berkas untuk kedua kondisi tetap dicatat secara terpisah. |
| `grouping.skipped` | Jumlah berkas yang berubah kurang dari `GROUPING_MIN_FILES`, sehingga pemanggilan untuk pengelompokan dilewati. Nilai `strategy` adalah `bundle_all` jika jumlah baris yang berubah di bawah `GROUPING_BUNDLE_LINE_THRESHOLD` (semua berkas dalam satu kelompok), atau `per_file` jika sama dengan atau di atas ambang itu (satu kelompok per berkas). Perubahan satu berkas selalu menggunakan `per_file` karena tidak ada berkas lain yang perlu dikelompokkan, berapa pun nilai ambangnya. Kondisi itu hanya dilaporkan di sini tanpa pesan di terminal. |
| `plan.skipped` | Satu kelompok berada di bawah kedua ambang perencanaan. Perubahan pada berkas dengan jumlah perubahan terbesar kurang dari `PLAN_MODE_LINE_THRESHOLD` baris, dan untuk kelompok dengan minimal dua berkas, total perubahan di bawah `PLAN_MODE_GROUP_LINE_THRESHOLD`. |
| `plan.failed` | Tahap perencanaan gagal dan loop utama berjalan tanpa rencana. |
| `token.threshold.exceeded` | Jumlah token prompt lebih dari 80% `MAX_TOKENS` (batas masukan), sehingga kelompok dilewati. |
| `subtask.error` | Subtugas sebuah kelompok gagal. Peristiwa dicatat dengan status span `Error`. |

Gunakan peristiwa ini untuk mendeteksi penurunan kualitas peninjauan sebelum pengguna menyadarinya.

## Pencatatan isi {#content-logging}

Telemetri hanya mengekspor **karakteristik** lalu lintas LLM, seperti jumlah, durasi, dan status. OCR **tidak pernah** menyertakan prompt atau respons asli dalam span maupun peristiwa. Data yang dikirim dari proses terbatas pada skema metrik dan peristiwa yang dijelaskan di atas.

Kunci konfigurasi `content_logging` dan variabel lingkungan `OCR_CONTENT_LOGGING=1` sudah diteruskan melalui lapisan konfigurasi, tetapi saat ini **tidak** mengendalikan jalur kode yang mengekspor isi prompt. Perlakukan flag ini sebagai opsi yang dicadangkan.

Untuk memeriksa data yang dikirim ke atau diterima dari LLM, gunakan transkrip JSONL lokal yang dibaca oleh [Penampil Sesi](../viewer/). Transkrip disimpan di disk dalam `~/.opencodereview/` dan tidak dikirim ke kolektor.

Untuk debugging lebih mendalam, tetapkan `OCR_RAW_LOGGING=1` untuk merekam satu entri JSONL per percobaan HTTP ke LLM, termasuk percobaan ulang SDK, di `raw/<encoded-repo>/<session-id>.jsonl` dalam direktori penyimpanan OCR (default `~/.opencodereview`). Kolektor yang memantau `raw/*/*.jsonl` juga menerima percobaan Analysis dari `ocr review --analysis`. Filter `task_type` berdasarkan `analysis_task` untuk permintaan utama Analysis atau `main_task` untuk permintaan utama Review. Keduanya menggunakan `memory_compression_task` untuk kompresi konteks.

Gunakan `verify_task` untuk memilih permintaan yang memverifikasi gabungan komentar dari semua kelompok peninjauan.

Perekaman mentah nonaktif secara default. Saat streaming aktif, perekaman membaca seluruh isi respons sebelum meneruskannya ke tahap pemrosesan berikutnya. Perekaman menyamarkan header dan menyimpan isi permintaan serta respons sebagaimana aslinya.

## Contoh penggunaan {#recipes}

### Eksportir konsol untuk debugging lokal {#console-exporter-for-local-debugging}

```bash
ocr config set telemetry.enabled true
ocr config set telemetry.exporter console
ocr review --commit HEAD
```

Span ditampilkan ke stdout dalam format yang mudah dibaca. Salurkan keluaran ke `less` untuk membaca hasil yang panjang.

### OTel Collector dengan Tempo dan Prometheus {#otel-collector-with-tempo-prometheus}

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

Kemudian, jalankan perintah berikut di shell:

```bash
export OCR_ENABLE_TELEMETRY=1
export OTEL_EXPORTER_OTLP_ENDPOINT=localhost:4317
ocr review --from main --to feature/branch
```

Buka Tempo, cari berdasarkan `service.name=open-code-review`, lalu klik salah satu trace untuk melihat seluruh pohon span.

### Datadog

Penerima OTLP di Datadog Agent menggunakan OTLP/gRPC secara default:

```bash
export OCR_ENABLE_TELEMETRY=1
export OTEL_EXPORTER_OTLP_ENDPOINT=localhost:4317
export OTEL_SERVICE_NAME=open-code-review
```

Span muncul di APM dengan nama layanan. Metrik LLM muncul di Metrics dengan label yang dijelaskan di atas.

### Menampilkan hasil eksekusi CI di dasbor {#ci-run-results-in-your-dashboard}

Tambahkan variabel lingkungan ke langkah yang sesuai dalam alur pemrosesan:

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

`OTEL_SERVICE_NAME` membedakan trace dari CI dan trace yang dihasilkan saat pengembang menjalankan OCR sendiri.

## Urutan prioritas konfigurasi {#resolution-priority}

Saat menyusun konfigurasi telemetri akhir, OCR menerapkan pengaturan dalam urutan berikut:

1. Nilai default (`enabled=false`, `exporter=console`, tanpa endpoint).
2. Kunci `telemetry.*` dari `~/.opencodereview/config.json`.
3. Variabel lingkungan, dengan prioritas tertinggi, **menimpa** nilai dalam berkas.

Dengan demikian, Anda dapat membiarkan `telemetry.enabled=false` dalam konfigurasi dan mengaktifkannya pada eksekusi tertentu dengan `OCR_ENABLE_TELEMETRY=1`.

## Pengambilan sampel dan beban tambahan {#sampling-and-overhead}

OCR mengekspor **semua data**. Pengambilan sampel tidak dapat dikonfigurasi di OCR. Jika perlu, atur pengambilan sampel OTel pada kolektor Anda. Pada peninjauan biasa, OCR menghasilkan:

- 1 span `review.run`, 1 span `diff.parse`, dan 1 span `subtask.execute.group.<group-key>` per kelompok yang ditinjau (beserta span turunannya, yaitu `plan.execute` / `main.loop`), ditambah 1 span `event.*` berdurasi singkat per peristiwa pada titik pengambilan keputusan, serta span `llm.request` dan `tool.execute.<tool-name>`.
- Jumlah span keseluruhan bergantung pada jumlah kelompok yang ditinjau, putaran peninjauan, permintaan LLM, dan eksekusi alat. Jumlah berkas saja tidak cukup untuk menentukannya.

Ekspor berjalan **secara asinkron dalam batch**, sehingga telemetri tidak memblokir loop peninjauan. Jika kolektor tidak dapat dijangkau, OCR mencatat peringatan dan tetap menghasilkan keluaran peninjauan seperti biasa.

## Pemecahan masalah {#troubleshooting}

| Gejala | Kemungkinan penyebab |
|---|---|
| Tidak ada data yang diekspor | `OCR_ENABLE_TELEMETRY` / `telemetry.enabled` belum ditetapkan. Secara default, telemetri **nonaktif**. |
| OTLP berjalan secara lokal, tetapi gagal di produksi | Periksa apakah protokol sesuai dengan kolektor. Protokol default adalah gRPC, sedangkan banyak layanan backend terkelola hanya menerima OTLP melalui HTTP. Tetapkan `OTEL_EXPORTER_OTLP_PROTOCOL=http/protobuf` dan gunakan port HTTP (`4318`, bukan `4317`). |
| Tidak ada data yang masuk atau pesan kesalahan | Eksportir dibuat saat pertama diperlukan. Jika endpoint salah, kegagalan terjadi diam-diam saat ekspor, bukan saat aplikasi dimulai. Periksa log akses kolektor untuk melihat path yang diminta. Untuk protokol HTTP, endpoint adalah URL dasar yang ditambahi path sinyal, sehingga `http://host:4318` mengirim permintaan POST ke `http://host:4318/v1/traces`. |
| Span muncul, tetapi metrik tidak ada | Beberapa kolektor hanya mengaktifkan alur pemrosesan trace secara default. Tambahkan alur pemrosesan `metrics` ke konfigurasi. |
| Prompt tidak muncul di span | OCR tidak pernah mengirimkan isi prompt lewat telemetri. Lihat [Pencatatan isi](#content-logging). Untuk memeriksa transkrip, gunakan [Penampil Sesi](../viewer/). |

## Lihat juga {#see-also}

- [Konfigurasi](../configuration/) — referensi lengkap kunci dalam namespace `telemetry.*`.
- [Arsitektur](../architecture/) — hal yang diukur oleh masing-masing span.
- [Dokumentasi OpenTelemetry](https://opentelemetry.io/docs/) — cara menyiapkan kolektor dan eksportir.
