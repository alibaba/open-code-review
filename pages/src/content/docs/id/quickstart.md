---
title: Mulai Cepat
sidebar:
  order: 3
---

Jalankan peninjauan kode pertama Anda dalam beberapa menit.

## Prasyarat {#prerequisites}

- **Git ≥ 2.41**
- **Node.js ≥ 18**
- **Kunci API LLM** (tidak diperlukan jika menggunakan [Mode Delegasi](../integrations/delegate/))

## Langkah 1 — Pasang CLI {#step-1-install-the-cli}

```bash
npm install -g @alibaba-group/open-code-review
```

```bash
ocr version
```

> Lihat [Instalasi](../installation/) untuk cara lain.

## Langkah 2 — Konfigurasikan LLM {#step-2-configure-an-llm}

> Jika menggunakan [Mode Delegasi](../integrations/delegate/), misalnya di Claude Code, model disediakan oleh agen host. Langsung ke Langkah 4.

```bash
ocr config provider
```

Perintah ini memungkinkan Anda memilih penyedia bawaan atau kustom, memasukkan kunci API, dan memilih model. Konfigurasi disimpan ke berkas, lalu `ocr llm test` dijalankan sekali untuk memeriksa endpoint. Untuk mengganti model nanti:

```bash
ocr config model
```

### Alternatif: perintah noninteraktif {#alternative-non-interactive-command}

Di CI atau lingkungan tanpa TUI, tulis langsung ke berkas konfigurasi yang sama dengan `ocr config set`:

```bash
ocr config set provider                    anthropic
ocr config set model                       claude-opus-5-5
ocr config set providers.anthropic.api_key sk-ant-xxxxxxxxxx
```

## Langkah 3 — Uji koneksi {#step-3-test-connectivity}

```bash
ocr llm test
```

Jika muncul pesan seperti `no valid LLM endpoint configured`, periksa kembali konfigurasi pada Langkah 2. Kode 401 atau 403 berarti token salah atau sudah kedaluwarsa.

## Langkah 4 — Jalankan peninjauan pertama {#step-4-run-your-first-review}

Buka direktori repositori Git mana pun, lalu jalankan:

```bash
cd path/to/your-repo

# Workspace mode — reviews staged + unstaged + untracked changes (default)
ocr review

# Branch range — reviews feature-branch's changes since it diverged from main (merge-base mode)
ocr review --from main --to feature-branch

# Single commit — reviews the diff that commit introduced
ocr review --commit abc123
```

> Lihat [Referensi CLI](../cli-reference/) untuk daftar lengkap flag `ocr review`, termasuk pengaturan konkurensi, format keluaran, mode audiens, dan konteks latar belakang, beserta semua subperintah lainnya.

### Ingin melihat dulu apa yang akan ditinjau? {#want-to-see-what-would-be-reviewed-first}

```bash
ocr review --preview              # workspace
ocr review -c abc123 --preview    # commit
```

### Keluaran JSON untuk integrasi sistem {#json-output-for-systems}

`--audience agent` menyembunyikan tampilan progres interaktif sehingga stdout hanya berisi JSON atau ringkasan akhir. Agen pemanggil dan skrip CI dapat langsung membaca keluaran ini.

```bash
ocr review --format json --audience agent > review.json
```

## Lihat Juga {#see-also}

- [Instalasi](../installation/) — semua cara pemasangan dan direktori penyimpanan status OCR.
- [Konfigurasi](../configuration/) — semua variabel lingkungan, kunci konfigurasi, dan penyedia bawaan.
- [Referensi CLI](../cli-reference/) — semua subperintah, flag, dan mode keluaran.
- [Aturan Peninjauan](../review-rules/) — sesuaikan apa yang ditinjau.
- [Integrasi](../integrations/coding-agents/) — siapkan OCR di agen pemrograman Anda atau jalankan di [CI/CD](../integrations/ci/).
- [FAQ](../faq/) — kesalahan yang umum dan cara mengatasinya.
