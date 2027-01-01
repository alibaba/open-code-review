---
title: Konfigurasi Lanjutan
---

Konfigurasi interaktif: [Konfigurasi Model](../configuration/) · [Opsi bersama](../cli-reference/#shared-options)

## Berkas konfigurasi dan prioritas {#configuration-file}

`ocr config set` menyimpan nilai di `~/.opencodereview/config.json` secara bawaan. `--provider` dan `--model` hanya berlaku untuk proses ini.

`--provider` diutamakan. Jika tidak ada, OCR memeriksa konfigurasi tersimpan, `OCR_LLM_*`, variabel Claude Code, lalu konfigurasi shell. Periksa sumber dengan `ocr llm test`.

Simpan dengan `ocr config set effort low` dan pulihkan nilai bawaan dengan `ocr config unset effort`.

## Penyiapan noninteraktif (CI atau lingkungan tanpa TUI) {#non-interactive-setup-ci-no-tui-environments}

Di CI tanpa konfigurasi tersimpan, atur URL, token, dan model sekaligus. Masukkan token melalui rahasia CI dan pilih protokol yang sesuai.

```bash
export OCR_LLM_URL="https://api.openai.com/v1/chat/completions"
export OCR_LLM_TOKEN="$OPENAI_API_KEY"
export OCR_LLM_MODEL="gpt-4.1"
export OCR_LLM_PROTOCOL=openai
ocr llm test
```

### Menggunakan kembali variabel lingkungan yang ada {#reuse-existing-environment-variables}

| Kolom | Keterangan |
| --- | --- |
| `OCR_LLM_URL` | Endpoint API |
| `OCR_LLM_TOKEN` | API key |
| `OCR_LLM_MODEL` | ID model |
| `OCR_LLM_PROTOCOL` | `anthropic` / `openai` / `openai-responses` · Menggantikan `OCR_USE_ANTHROPIC`. |
| `OCR_LLM_AUTH_HEADER` | Anthropic: `x-api-key` / `Authorization` |
| `OCR_LLM_EXTRA_HEADERS` | `key=value,key2=value2` |
| `OCR_LLM_TIMEOUT` | Batas waktu permintaan dalam detik, menggantikan `timeout_sec`. |
| `OCR_LANGUAGE` | Bahasa jika `language` kosong. |
| `OCR_HOME` | `~/.opencodereview` · Lokasi penyimpanan status OCR |

Claude Code: `ANTHROPIC_BASE_URL` + `ANTHROPIC_AUTH_TOKEN` + `ANTHROPIC_MODEL`.

## Pengaturan penyedia {#provider-options}

Gunakan `providers.<name>` untuk penyedia bawaan dan `custom_providers.<name>` untuk gateway sendiri. Jika nama mengandung titik, pilih penyedia terlebih dahulu.

### Pencocokan nama penyedia {#provider-name-matching}

`ocr config`, pemilih interaktif, dan `--provider` pada `review` dan `scan` menggunakan aturan yang sama untuk mencari penyedia tersimpan.

- Kunci yang sama persis, termasuk huruf besar/kecil, diutamakan. Jika tidak ada, satu kecocokan tanpa membedakan huruf besar/kecil menggunakan kunci tersimpan dan mempertahankan ejaannya.
- Jika tidak ada kecocokan tersimpan, aturan pembuatan atau tidak-ditemukan yang ada tetap berlaku. Pengaturan pertama penyedia bawaan memakai ejaan registri (`openai`); penyedia kustom baru mempertahankan ejaan masukan (`My-Gateway`).
- Jika ada beberapa kecocokan, gunakan ejaan tersimpan yang persis sama. Misalnya, jika entri lama `OpenAI` dan `openai` sudah ada, `OPENAI` melaporkan ambiguitas dengan nama yang diurutkan sebelum penulisan atau permintaan model. Aturan yang sama berlaku untuk penyedia kustom.

Membaca, memilih, atau menyunting entri bukanlah penggantian nama: OCR tidak pernah memigrasikan atau menggabungkan kunci secara diam-diam, dan ID model tidak berubah. Pembuatan atau penggantian nama penyedia kustom secara eksplisit menolak benturan dengan penyedia lain tanpa membedakan huruf besar/kecil; nama penyedia bawaan dicadangkan untuk kedua operasi tersebut.

Tab Official pada TUI memiliki satu baris per preset, bukan per kunci lama yang tersimpan. Gunakan `ocr config set provider <name>` dengan ejaan tersimpan yang persis sama untuk beralih di antara entri bawaan lama yang hanya berbeda huruf besar/kecil.

### Mengganti URL dasar penyedia bawaan {#overriding-a-built-in-provider-s-base-url}

Gateway menerima kode dan kredensial. Gunakan hanya gateway tepercaya. Endpoint ChatGPT tidak dapat diubah. [Masuk dengan ChatGPT (Pratinjau)](../chatgpt-preview/)

```bash
ocr config set providers.openai.url https://gateway.example.com/v1
```

### Penyedia kustom {#custom-providers}

| `protocol` | API | `url` |
| --- | --- | --- |
| `openai` | Chat Completions | `https://api.openai.com/v1` |
| `openai-responses` | Responses | `https://api.openai.com/v1` |
| `anthropic` | Messages | `https://api.anthropic.com` |
| `anthropic-bedrock` | Amazon Bedrock | `aws_region` |

Masukkan alamat dasar API tanpa jalur permintaan. Contoh Ollama dengan model yang mendukung pemanggilan alat:

```bash
ocr config set provider ollama
ocr config set custom_providers.ollama.protocol openai
ocr config set custom_providers.ollama.url http://127.0.0.1:11434/v1
ocr config set custom_providers.ollama.model qwen3:32b
ocr config set custom_providers.ollama.api_key ollama
ocr llm test
```

### AWS Bedrock

Protokol bawaan `anthropic-bedrock` memakai kredensial AWS, bukan kunci API. Pilih model atau profil inferensi yang tersedia di wilayah Anda.

| Kolom | Arti |
| --- | --- |
| `providers.bedrock.aws_region` | Wilayah host `bedrock-runtime` yang melayani permintaan. Jika kosong, gunakan `AWS_REGION` atau profil aktif. |
| `providers.bedrock.aws_profile` | Nama profil yang digunakan untuk mencari kredensial. Jika kosong, gunakan `AWS_PROFILE` atau rantai kredensial dari lingkungan saat ini. |

<details>
<summary>AWS CLI · Bedrock</summary>

```bash
aws bedrock list-inference-profiles --region us-west-2
```

Isi `BEDROCK_MODEL_ID` dengan ID profil pilihan.

```bash
ocr config set provider bedrock
ocr config set providers.bedrock.aws_region us-west-2
ocr config set model "$BEDROCK_MODEL_ID"
```

</details>

### Menggunakan CC-Switch {#using-cc-switch}

- Anthropic: `ocr config set providers.anthropic.url http://127.0.0.1:15721`
- OpenAI: `ocr config set providers.openai.url http://127.0.0.1:15721/v1`

## Mengambil kunci API dari perintah {#api-key-from-a-command}

Urutan kunci: `api_key` → `api_key_cmd` → variabel lingkungan penyedia bawaan. Penyedia kustom tidak membacanya otomatis.

Gunakan hanya konfigurasi tepercaya karena perintah dijalankan di shell. Perintah harus berhasil dalam 60 detik dan mencetak satu baris yang tidak kosong (maksimal 64 KiB). Jika gagal, kunci lain tidak dicoba.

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

## Batas waktu {#timeouts}

Batas terpendek berlaku. Menaikkan `--timeout` saja tidak mengatasi `LLM request timeout`.

| Flag | Default | Keterangan |
| --- | --- | --- |
| `--timeout` | 15 menit | Per tugas, termasuk percobaan ulang. Tinjauan: 15/30/45 menit sesuai tingkat. `0` tanpa batas. |
| `timeout_sec` | 300 detik | Per permintaan model. `0` nilai bawaan. |
| `OCR_LLM_TIMEOUT` | — | Menggantikan batas waktu penyedia dalam detik. |

```bash
ocr config set providers.openai.timeout_sec 600
```

### Jumlah percobaan ulang {#retry-attempts}

`max_retries` membatasi percobaan ulang per permintaan (0–10, bawaan 5). `0` menonaktifkannya. Permintaan paket ChatGPT dan yang melampaui batas waktu tidak diulang. Untuk model lambat naikkan `timeout_sec`.

```bash
ocr config set providers.openai.max_retries 1
```

### Kode status tambahan untuk percobaan ulang {#additional-retry-status-codes}

408, 409, 429, dan 5xx sudah dicoba ulang. Tambahkan kode 4xx lain hanya jika dipakai penyedia untuk galat sementara.

`ocr config set custom_providers.gateway.retry_codes 400,403`

## Batas prompt {#prompt-limit}

`max_tokens` membatasi masukan per subtugas, bukan keluaran atau biaya total. Opsi CLI menggantikan nilai tersimpan untuk satu proses.

Nilai bawaan: `review` 200.000 token, `scan` 58.888.

Anggaran lunak tinjauan dan analisis terpisah. `0` tanpa batas. Periksa kelengkapan hasil.

```bash
ocr review --analysis --max-tokens-budget 100000 --analysis-max-tokens-budget 30000
```

### Kedalaman peninjauan {#review-effort}

`low` / `medium` / `high` · [Tinjauan Kode](../review/#effort)

```bash
ocr review --effort high
```

## Mengirim kolom khusus vendor {#send-vendor-specific-fields}

`extra_body` menerima objek JSON, `extra_headers` pasangan `kunci=nilai` dipisahkan koma. Gunakan bidang yang didukung penyedia.

### Afinitas sesi untuk cache prompt {#session-affinity-for-prompt-caching}

Gunakan `{ocr_session_key}` di salah satu bidang untuk mengirim kunci tetap per percakapan.

```bash
ocr config set providers.openai.extra_body '{"prompt_cache_key":"{ocr_session_key}"}'
```

```bash
ocr config set custom_providers.gateway.extra_headers "x-session-affinity={ocr_session_key}"
```

## `ocr config unset` {#reset-settings}

Untuk satu bidang gunakan `providers.<name>.<field>` meski penyedia kustom. `unset custom_providers.<name>` menghapus seluruh entri. `unset provider` menghapus pilihan penyedia dan model.

Pada `ocr config unset custom_providers.<name>`, nama tersimpan lengkap yang sama persis diutamakan, termasuk titik. Kecocokan nama lengkap tanpa membedakan huruf besar/kecil yang bersaing dengan path kolom tambahan yang valid untuk penyedia yang sudah tersimpan ditolak sebagai ambigu; preset yang belum dikonfigurasi saja bukan path kolom pesaing.

`timeout_sec` · `max_retries` · `retry_codes` · `extra_body` · `extra_headers`

```bash
ocr config unset providers.openai.timeout_sec
```

## Lokasi penyimpanan status OCR {#where-ocr-stores-state}

Tetapkan jalur absolut `OCR_HOME` yang sama untuk konfigurasi, tinjauan, dan penampil. Data lama tidak dipindah otomatis. Kosongkan atau hapus `OCR_HOME` saat memakai pembantu PR GitHub.

| Kolom | Keterangan |
| --- | --- |
| `config.json` | [Konfigurasi Model](../configuration/) |
| `rule.json` | [Aturan Peninjauan](../review-rules/) |
| `sessions/` | [Penampil Sesi](../viewer/) |
| `raw/` | [`OCR_RAW_LOGGING`](../telemetry/#content-logging) |

`OCR_HOME` tidak memindahkan aturan proyek atau berkas pembaruan npm. [Instalasi](../installation/)
