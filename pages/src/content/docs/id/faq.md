---
title: FAQ
---

## Konfigurasi dan proses mulai {#configuration-startup}

### `no valid LLM endpoint configured`

Jalankan `ocr config provider` di terminal. Untuk memakai model agen, pilih mode delegasi. [Konfigurasi Model](../configuration/) · [Mode Delegasi](../integrations/delegate/)

### `ocr llm test` menampilkan sumber yang salah {#ocr-llm-test-shows-the-wrong-source}

Periksa `Source`. Penyedia tersimpan diutamakan daripada endpoint dari lingkungan. Gunakan `--provider` untuk satu proses. [Konfigurasi Lanjutan](../advanced-configuration/#configuration-file)

### `ocr llm test` mengembalikan 401 / 403 {#401-403-from-ocr-llm-test}

Periksa penyedia, masa berlaku kredensial, dan akses model. Atur ulang secara lokal, bukan di percakapan agen.

```bash
ocr llm test
```

### `not a git repository`

Jalankan di repositori Git atau gunakan `--repo /path/to/repo`.

### “No tool calls parsed” (model lokal / Ollama) {#no-tool-calls-parsed-local-models-ollama}

Pastikan model dan endpoint mendukung pemanggilan alat native. Periksa batas waktu jika model lokal lambat. [Konfigurasi Lanjutan](../advanced-configuration/#timeouts)

## Penyaringan dan aturan {#filtering-rules}

### Berkas saya tidak ditinjau {#my-file-isn-t-being-reviewed}

Tambahkan `--preview` ke perintah semula untuk melihat alasan pengecualian tanpa memanggil model. Untuk commit terakhir:

```bash
ocr review --commit HEAD --preview
```

[Aturan Peninjauan](../review-rules/#how-files-are-filtered)

### Aturan kustom saya tidak diterapkan {#my-custom-rule-isn-t-firing}

Periksa `Source` dan `Pattern`. Aturan pertama yang cocok berlaku. Dahulukan jalur yang lebih spesifik.

```bash
ocr rules check src/api/user.go
```

## Peninjauan {#reviews}

### Berkas tidak mendapat komentar. Apakah berkas itu sudah ditinjau? {#a-file-shows-zero-comments-was-it-actually-reviewed}

Periksa **Files Reviewed** di sesi `ocr viewer`. Berkas yang ditinjau bisa saja tidak menghasilkan komentar. [Penampil Sesi](../viewer/)

### Ambang token terlampaui {#token-threshold-exceeded}

Bagi perubahan besar menjadi commit kecil atau kecualikan berkas hasil generasi. Persempit cakupan sebelum menaikkan batas.

### Bagaimana cara mengaktifkan perencanaan peninjauan? {#how-do-i-enable-review-planning}

Secara default, perencanaan peninjauan dinonaktifkan. Dengan `ocr review --plan`, OCR menentukan apakah setiap grup memerlukan perencanaan. Opsi ini hanya berlaku untuk peninjauan kali ini.

### “Max tool requests reached”

Batas putaran alat tercapai. Periksa galat berulang sebelum menaikkan `--max-tools`. [Penampil Sesi](../viewer/)

### Mengapa perintah gagal meski ada temuan? {#some-sub-agents-fail-why-is-the-exit-code-non-zero}

Batas waktu atau galat penyedia bisa menyebabkan sebagian perubahan terlewat. Periksa peringatan dan `manifest.coverage.failed` sebelum mencoba lagi. [Kode keluar](../cli-reference/#exit-codes)

## Keluaran dan integrasi {#output-integration}

### `--audience agent` masih menampilkan baris progres {#audience-agent-still-has-progress-lines}

`--audience agent` menyembunyikan progres, bukan galat pada stderr. Simpan JSON terpisah:

```bash
ocr review --audience agent --format json -o review.json
```

### `comments: []` {#json-output-is-filesreviewed-0-comments}

`skipped` berarti tidak ada yang ditinjau. Jika `complete`, berkas terpilih telah ditinjau tanpa temuan. [JSON](../cli-reference/#json)

### Di mana JSONL sesi disimpan? {#where-do-session-jsonls-live}

`<OCR_HOME>/sessions/` (`~/.opencodereview/sessions/`) · [Konfigurasi Lanjutan](../advanced-configuration/)

## Kinerja dan biaya {#performance-cost}

### Bagaimana cara melihat biaya penggunaan token? {#how-can-i-tell-what-tokens-cost-what}

`ocr viewer` → **Token Usage** · [Penampil Sesi](../viewer/) · [Telemetri](../telemetry/)

### Bagaimana cara mengurangi panggilan LLM? {#how-do-i-reduce-llm-calls}

Kecualikan berkas hasil generasi dan coba `--effort low`. Untuk perubahan besar, tetapkan anggaran token dan periksa kelengkapan hasil. [Konfigurasi Lanjutan](../advanced-configuration/)

```bash
ocr review --effort low --exclude '**/generated/**'
```

## Privasi dan keamanan {#privacy-security}

### Apakah OCR mengirim kode saya ke layanan lain? {#does-ocr-send-my-code-anywhere}

`review` mengirim perubahan dan kode terkait ke penyedia, `scan` mengirim berkas lengkap. Delegasi memakai model agen. Log lokal juga bisa memuat kode. [Telemetri](../telemetry/#content-logging)

### Bisakah saya menyamarkan rahasia sebelum dikirim ke LLM? {#can-i-redact-secrets-before-they-re-sent-to-the-llm}

OCR tidak otomatis menyamarkan rahasia dalam berkas. Hapus dari perubahan dan konteks sebelum dikirim. Jangan unggah log sensitif ke isu publik.

## Lain-lain {#misc}

### Di mana catatan perubahannya? {#where-s-the-changelog}

[GitHub Releases](https://github.com/alibaba/open-code-review/releases)

### Bagaimana cara menghapus OCR? {#how-do-i-uninstall}

[Instalasi](../installation/) · [Konfigurasi Lanjutan](../advanced-configuration/)
